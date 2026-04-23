import os
import uuid
import logging
import redis
import boto3
import json
import pandas as pd
import re
from internal.config import REDIS_URL, UPLOAD_DIR, MINIO_ENDPOINT, MINIO_ACCESS_KEY, MINIO_SECRET_KEY, S3_BUCKET
from internal.utils import get_db_connection, send_telegram_notification, sanitize_table_name
from internal.spark_processor import get_spark_session, stream_csv_to_iceberg, stream_excel_to_iceberg, fix_dtypes

logging.basicConfig(level=logging.INFO, format='%(asctime)s - %(levelname)s - %(message)s')
rdb = redis.Redis.from_url(REDIS_URL)

def download_from_s3(session_id, file_name, filepath):
    if not MINIO_ENDPOINT:
        return False
        
    logging.info(f"Downloading {file_name} (ID: {session_id}) from S3...")
    try:
        s3 = boto3.client('s3', 
            endpoint_url=MINIO_ENDPOINT,
            aws_access_key_id=MINIO_ACCESS_KEY,
            aws_secret_access_key=MINIO_SECRET_KEY)
        s3.download_file(S3_BUCKET, file_name, filepath)
        return True
    except Exception as e:
        logging.error(f"S3 Download failed: {e}")
        return False

def process_file(session_id: str, file_name: str):
    # User mentioned files are in 'uploads/' directory on S3 based on example
    # but the backend PushToRemote used just session.FileName.
    # However, local path uses session_id
    filepath = os.path.join(UPLOAD_DIR, session_id)
    
    if not os.path.exists(filepath):
        if not download_from_s3(session_id, file_name, filepath):
            logging.error(f"File {file_name} not available locally or in S3.")
            return

    table_name = sanitize_table_name(file_name)
    logging.info(f"Processing {file_name} -> {table_name}")

    try:
        spark = get_spark_session()
        ext = file_name.split('.')[-1].lower()
        
        if ext in ['xls', 'xlsx']:
            stream_excel_to_iceberg(spark, filepath, table_name)
        elif ext == 'parquet':
            df = fix_dtypes(pd.read_parquet(filepath))
            df.columns = [re.sub(r'[^a-zA-Z0-9_\-]', '', str(col)).strip() for col in df.columns]
            spark.createDataFrame(df).write.format("iceberg").mode("append").saveAsTable(table_name)
        elif ext == 'csv':
            stream_csv_to_iceberg(spark, filepath, table_name)
        else:
            logging.warning(f"Unsupported format: {ext}")
            return
            
        send_telegram_notification(f"✅ <b>Spark Ingestion Success</b>\nFile: {file_name}\nTable: {table_name}")

    except Exception as e:
        logging.error(f"Ingestion failed: {e}", exc_info=True)
        send_telegram_notification(f"❌ <b>Spark Ingestion Error</b>\nFile: {file_name}\nError: {str(e)[:200]}")

def main():
    logging.info("Spark Worker listening...")
    pubsub = rdb.pubsub()
    pubsub.subscribe('upload_completed')

    for message in pubsub.listen():
        if message['type'] == 'message':
            try:
                data = json.loads(message['data'].decode('utf-8'))
                session_id = data.get('id')
                file_name = data.get('filename')
                if session_id and file_name:
                    process_file(session_id, file_name)
                else:
                    logging.error(f"Invalid message format: {data}")
            except Exception as e:
                logging.error(f"Failed to process message: {e}")

if __name__ == "__main__":
    main()
