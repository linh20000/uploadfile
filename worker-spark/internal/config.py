import os

SPARK_REMOTE = os.getenv("SPARK_REMOTE", "sc://45.32.102.67:15002")
DB_URL = os.getenv("DB_URL")
MINIO_ENDPOINT = os.getenv("MINIO_ENDPOINT")
MINIO_ACCESS_KEY = os.getenv("MINIO_ACCESS_KEY")
MINIO_SECRET_KEY = os.getenv("MINIO_SECRET_KEY")
S3_BUCKET = os.getenv("S3_BUCKET", "uploads")
WAREHOUSE_PATH = os.getenv("WAREHOUSE_PATH", "s3a://analytics/warehouse/")

TELEGRAM_BOT_TOKEN = os.getenv("TELEGRAM_BOT_TOKEN")
TELEGRAM_CHAT_ID = os.getenv("TELEGRAM_CHAT_ID")

REDIS_URL = os.getenv("REDIS_URL", "redis://redis:6379")
if not REDIS_URL.startswith("redis://"):
    REDIS_URL = f"redis://{REDIS_URL}"

UPLOAD_DIR = os.getenv("UPLOAD_DIR", "/data/uploads")
