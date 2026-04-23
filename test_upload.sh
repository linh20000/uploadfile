#!/bin/bash
set -e

echo "Generating 5MB test CSV file..."
awk 'BEGIN {
  print "id,name,age,score"
  for(i=1;i<=100000;i++) {
    print i ",User" i "," (i%50+20) "," (i%100)
  }
}' > ./test_data.csv

echo "Calculating SHA-256..."
HASH=$(shasum -a 256 ./test_data.csv | awk '{print $1}')
echo "Hash: $HASH"

SIZE=$(stat -c%s ./test_data.csv 2>/dev/null || stat -f%z ./test_data.csv)
echo "Size: $SIZE bytes"

echo "1. Handshake..."
HANDSHAKE_RESPONSE=$(curl -s -X POST http://localhost:8081/handshake \
  -H "Content-Type: application/json" \
  -d "{\"fileName\": \"test_data.csv\", \"fileSize\": $SIZE, \"fileHash\": \"$HASH\", \"chunkSize\": 10485760}")

UPLOAD_ID=$(echo $HANDSHAKE_RESPONSE | sed -n 's/.*"uploadId":"\([^"]*\)".*/\1/p')
echo "Received Upload ID: $UPLOAD_ID"

echo "2. Uploading Chunks (10MB each)..."
CHUNK_SIZE=10485760
for i in {0..4}; do
  START=$((i * CHUNK_SIZE))
  END=$((START + CHUNK_SIZE))
  if [ $END -gt $SIZE ]; then
    END=$SIZE
  fi
  REAL_END=$((END - 1))
  
  if [ $START -ge $SIZE ]; then
    break
  fi
  
  echo "Uploading chunk $i ($START-$REAL_END/$SIZE)..."
  dd if=./test_data.csv bs=1 skip=$START count=$((END - START)) 2>/dev/null | \
  curl -s -X PUT http://localhost:8081/upload/$UPLOAD_ID \
    -H "Content-Range: bytes $START-$REAL_END/$SIZE" \
    --data-binary @-
    
  echo ""
done

echo "3. Status Check..."
curl -s http://localhost:8081/status/$UPLOAD_ID
echo ""

echo "4. Finalizing..."
curl -s -X POST http://localhost:8081/finalize/$UPLOAD_ID
echo ""

echo "Test Complete! Check worker-spark logs!"

# Clean up
rm ./test_data.csv
