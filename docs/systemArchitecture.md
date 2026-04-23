# MODULAR SYSTEM DESIGN: 10GB UPLOAD

## 1. Services Breakdown
- **Auth Service:** Golang (JWT & Bcrypt) + PostgreSQL. Quản lý người dùng, phân quyền (Role/Permission).
- **Ingestion Service:** Golang (SOLID Clean Architecture). Bảo mật bằng JWT Middleware.
- **State Service:** Redis (Bitset) + Pub/Sub.
- **Storage Service:** Storage Repository (Local SSD + S3 fallback/push).
- **Worker Service:** Python (Data Processing).

## 2. Key Advantages
- **Scalability:** Có thể scale riêng Ingestion Service khi có nhiều user upload.
- **Security:** Layer xác thực JWT bảo vệ tài nguyên và phân quyền người dùng (User/Admin).
- **Reliability:** Nếu Worker xử lý hậu kỳ bị sập, dữ liệu file vẫn an toàn trong Storage và State vẫn lưu trong Redis.

## 3. Communication & Security Patterns
- **Authentication:** JWT (JSON Web Token) với phân quyền RBAC.
- **Roles:** 
  - `admin`: Toàn quyền thao tác hệ thống.
  - `user`: Truy cập dựa trên danh sách `permissions` (upload, download, convert, etc.).
- **Saga Pattern (Choreography):** 
  - `Finalize` triggers a distributed workflow: Local Check -> S3 Push -> DB Completion -> Event Notification.
- **Circuit Breaker:** Implemented for all S3 operations to prevent cascading failures.


TÀI LIỆU THIẾT KẾ HỆ THỐNG UPLOAD FILE 10GB (MODULAR & DOCKERIZED)1. Tổng quan Stack công nghệ (Tech Stack)Hệ thống được chia thành các Layer tách biệt để tối ưu hóa hiệu suất và khả năng mở rộng:Thành phầnCông nghệVai trò chínhFrontend (FE)React/Vue + Web WorkersChia nhỏ file, tính Hash SHA-256, điều phối luồng Async.Backend (BE)Golang (Gin/Fiber)Tiếp nhận Chunk, ghi dữ liệu vào Slot (WriteAt), cập nhật trạng thái Redis.WorkerPython hoặc GoXử lý hậu kỳ: Verify Hash tổng, quét virus, di chuyển file.State & MessageRedisLưu trữ Bitset (tiến độ) và làm Message Broker (Pub/Sub).DatabasePostgreSQLLưu trữ Metadata của file và thông tin phiên Upload.InfrastuctureDocker & Docker ComposeĐóng gói module và quản lý tài nguyên (Shared Volume).2. Kiến trúc Module hóa (Modular Design)Hệ thống vận hành thông qua sự phối hợp của 3 Module chính được tách biệt hoàn toàn:A. Module Frontend (Client-side)Xử lý song song: Chia file 10GB thành các mảnh 10MB-20MB. Sử dụng 3-5 luồng upload đồng thời.Web Worker: Thực hiện tính toán Hash để không gây đơ giao diện.Resumable Logic: Trước khi upload, hỏi BE các dải byte còn thiếu để gửi bù.B. Module Backend Ingestion (API Server)Nhiệm vụ: Chỉ tập trung vào việc nhận dữ liệu và ghi xuống đĩa (I/O Bound).Random Access Write: Sử dụng file.WriteAt(data, offset) để ghi dữ liệu trực tiếp vào đúng vị trí trong file tổng mà không cần chờ đợi các mảnh khác.Idempotency: Kiểm tra Redis Bitset trước khi ghi; nếu mảnh đã tồn tại thì bỏ qua để tiết kiệm tài nguyên.C. Module Worker (Background Processor)
Nhiệm vụ: Xử lý các tác vụ nặng về CPU (CPU Bound).
Workflow: 
1. BE báo file đã hoàn tất và đã được đẩy lên S3.
2. Worker nhận tín hiệu từ Redis Pub/Sub.
3. Worker kiểm tra file tại Shared Volume hoặc tải từ S3 (MinIO).
4. Worker thực hiện verify Hash và đẩy dữ liệu vào Spark Connect / Iceberg.

4. Cơ chế S3 Integration & Toàn vẹn dữ liệu
- **S3 Upload:** Sau khi lấp đầy 100% Slot cục bộ, Ingestion Service (Go) sẽ đẩy toàn bộ file lên S3 (S3-compatible API như MinIO) để lưu trữ bền vững.
- **Idempotency:** Mỗi object trong S3 được đặt tên theo Session_ID để đảm bảo không bị ghi đè chéo giữa các phiên upload.
- **Verification:** Worker tính toán Hash SHA-256 sau khi tải từ S3/Shared Volume. Chỉ khi khớp với Hash ban đầu, file mới được coi là hợp lệ.

5. Cấu hình Môi trường (.env)
```env
# S3 / Minio configuration
S3_ENDPOINT=http://floci-aws:4566
S3_ACCESS_KEY=admin
S3_SECRET_KEY=password
S3_BUCKET=uploads
S3_REGION=us-east-1
```
5. Nội dung file Docker Compose mẫuYAMLversion: '3.8'
services:
  redis:
    image: redis:alpine
    container_name: upload_redis

  backend:
    build: ./backend
    volumes:
      - file_data:/data/uploads
    depends_on:
      - redis
    environment:
      - REDIS_HOST=redis

  worker:
    build: ./worker
    volumes:
      - file_data:/data/uploads
    depends_on:
      - redis
    environment:
      - REDIS_HOST=redis

volumes:
  file_data: # Thư mục dùng chung giữa BE và Worker