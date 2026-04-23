import logging
import requests
import psycopg2
import re
import os
from contextlib import contextmanager
from .config import DB_URL, TELEGRAM_BOT_TOKEN, TELEGRAM_CHAT_ID

@contextmanager
def get_db_connection():
    conn = psycopg2.connect(DB_URL)
    try:
        yield conn
    finally:
        conn.close()

def send_telegram_notification(message):
    if not TELEGRAM_BOT_TOKEN or not TELEGRAM_CHAT_ID:
        return
    try:
        url = f"https://api.telegram.org/bot{TELEGRAM_BOT_TOKEN}/sendMessage"
        payload = {"chat_id": TELEGRAM_CHAT_ID, "text": message, "parse_mode": "HTML"}
        requests.post(url, json=payload, timeout=5)
    except Exception as e:
        logging.error(f"Telegram error: {e}")

def sanitize_table_name(filename):
    base = os.path.splitext(filename)[0]
    clean = re.sub(r'[^a-zA-Z0-9]', '_', base).lower()
    if not clean[0].isalpha():
        clean = "tbl_" + clean
    return f"iceberg.default.{clean}"
