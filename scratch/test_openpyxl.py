from openpyxl import load_workbook
import os
import zipfile
import io

# Create a dummy xlsx structure in memory
buf = io.BytesIO()
with zipfile.ZipFile(buf, 'w') as zf:
    zf.writestr('[Content_Types].xml', '<Types></Types>')

# Save to a file without extension
test_path = '/Users/linhnq2000/IdeaProjects/infra-ops/infrastructure/docker/uploadfile/scratch/test_no_ext'
with open(test_path, 'wb') as f:
    f.write(buf.getvalue())

try:
    load_workbook(filename=test_path)
    print("Success without extension")
except Exception as e:
    print(f"Failed without extension: {e}")

# Save to a file with extension
test_path_ext = '/Users/linhnq2000/IdeaProjects/infra-ops/infrastructure/docker/uploadfile/scratch/test_ext.xlsx'
with open(test_path_ext, 'wb') as f:
    f.write(buf.getvalue())

try:
    load_workbook(filename=test_path_ext)
    print("Success with extension")
except Exception as e:
    print(f"Failed with extension: {e}")

os.remove(test_path)
os.remove(test_path_ext)
