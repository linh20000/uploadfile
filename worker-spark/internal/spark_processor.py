import logging
import re
import pandas as pd
import numpy as np
from pyspark.sql import SparkSession
from openpyxl import load_workbook
from .config import SPARK_REMOTE, MINIO_ENDPOINT, MINIO_ACCESS_KEY, MINIO_SECRET_KEY, WAREHOUSE_PATH

def fix_dtypes(df):
    for col in df.columns:
        if df[col].dtype == 'object':
            df[col] = df[col].astype(str).replace(['nan', 'None', 'NaN', 'NAT'], np.nan)
    return df

def get_spark_session():
    return SparkSession.builder.remote(SPARK_REMOTE) \
        .config("spark.hadoop.fs.s3a.endpoint", MINIO_ENDPOINT) \
        .config("spark.hadoop.fs.s3a.access.key", MINIO_ACCESS_KEY) \
        .config("spark.hadoop.fs.s3a.secret.key", MINIO_SECRET_KEY) \
        .config("spark.sql.catalog.iceberg.warehouse", WAREHOUSE_PATH) \
        .config("spark.hadoop.fs.s3a.path.style.access", "true") \
        .config("spark.sql.catalog.iceberg", "org.apache.iceberg.spark.SparkCatalog") \
        .config("spark.sql.catalog.iceberg.type", "hadoop") \
        .getOrCreate()

def stream_csv_to_iceberg(spark: SparkSession, filepath: str, table_name: str, chunk_size=50000):
    logging.info(f"Streaming CSV {filepath} -> {table_name}")
    chunk_iterator = pd.read_csv(filepath, chunksize=chunk_size, engine='python')
    for i, chunk in enumerate(chunk_iterator):
        chunk.columns = [re.sub(r'[^a-zA-Z0-9_\-]', '', str(col)).strip() for col in chunk.columns]
        chunk = fix_dtypes(chunk)
        sdf = spark.createDataFrame(chunk)
        sdf.write.format("iceberg").mode("append").saveAsTable(table_name)

def stream_excel_to_iceberg(spark: SparkSession, filepath: str, table_name: str, batch_size=20000):
    logging.info(f"Parsing Excel {filepath} -> {table_name}")
    with open(filepath, 'rb') as f:
        wb = load_workbook(filename=f, read_only=True, data_only=True)
        ws = wb.active
        rows_iter = ws.rows
        
        header_row = next(rows_iter)
        headers = [re.sub(r'[^a-zA-Z0-9_\-]', '', str(cell.value or f"col_{i}")).strip() for i, cell in enumerate(header_row)]
        
        batch = []
        for row in rows_iter:
            batch.append([cell.value for cell in row])
            if len(batch) >= batch_size:
                df_chunk = fix_dtypes(pd.DataFrame(batch, columns=headers))
                spark.createDataFrame(df_chunk).write.format("iceberg").mode("append").saveAsTable(table_name)
                batch = []
        
        if batch:
            df_chunk = fix_dtypes(pd.DataFrame(batch, columns=headers))
            spark.createDataFrame(df_chunk).write.format("iceberg").mode("append").saveAsTable(table_name)
        wb.close()
