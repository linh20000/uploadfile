#!/bin/bash
set -e

# Configuration
API_URL="http://localhost:8081"
USERNAME="testuser_$(date +%s)"
PASSWORD="password123"
EMAIL="$USERNAME@example.com"

echo "1. Registering user..."
curl -s -X POST "$API_URL/register" \
  -H "Content-Type: application/json" \
  -d "{\"username\": \"$USERNAME\", \"email\": \"$EMAIL\", \"password\": \"$PASSWORD\", \"role\": \"admin\"}"
echo -e "\nUser $USERNAME registered."

echo "2. Logging in..."
LOGIN_RESP=$(curl -s -X POST "$API_URL/login" \
  -H "Content-Type: application/json" \
  -d "{\"username\": \"$USERNAME\", \"password\": \"$PASSWORD\"}")

TOKEN=$(echo $LOGIN_RESP | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')

if [ -z "$TOKEN" ]; then
    echo "Login failed, no token received."
    exit 1
fi
echo "Login successful. Token acquired."

echo "3. Generating 5MB test file..."
head -c 5M /dev/urandom > ./test_data.bin
HASH=$(shasum -a 256 ./test_data.bin | awk '{print $1}')
SIZE=$(stat -f%z ./test_data.bin 2>/dev/null || stat -c%s ./test_data.bin)

echo "4. Handshake (Authorized)..."
HANDSHAKE_RESP=$(curl -s -X POST "$API_URL/api/handshake" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"fileName\": \"test_data.bin\", \"fileSize\": $SIZE, \"fileHash\": \"$HASH\", \"chunkSize\": 10485760}")

UPLOAD_ID=$(echo $HANDSHAKE_RESP | sed -n 's/.*"uploadId":"\([^"]*\)".*/\1/p')
echo "Upload ID: $UPLOAD_ID"

echo "5. Uploading Chunk (Authorized)..."
curl -s -X PUT "$API_URL/api/upload/$UPLOAD_ID" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Range: bytes 0-$((SIZE-1))/$SIZE" \
  --data-binary @./test_data.bin
echo -e "\nChunk uploaded."

echo "6. Finalizing (Authorized)..."
curl -s -X POST "$API_URL/api/finalize/$UPLOAD_ID" \
  -H "Authorization: Bearer $TOKEN"
echo -e "\nFinalize request sent."

echo "Test Flow Complete! Verify via Worker logs and S3."
rm ./test_data.bin
