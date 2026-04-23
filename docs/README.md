ĐẶC TẢ KỸ THUẬT: HỆ THỐNG UPLOAD FILE DUNG LƯỢNG LỚN (10GB+)
Công nghệ cốt lõi: Chunking, Async Parallel, Byte-Range Offset, Idempotency & Bitset.

1. Giai đoạn Khởi tạo (Pre-upload Handshake)
Trước khi gửi byte dữ liệu đầu tiên, Frontend (FE) và Backend (BE) phải thực hiện bước "bắt tay" để thiết lập phiên làm việc.
* FE chuẩn bị Metadata:
    * Tính toán mã Hash tổng của file (SHA-256) bằng Web Worker để tránh treo trình duyệt.
    * Lấy kích thước chính xác từng Byte (file.size).
* BE thực hiện kiểm tra (Pre-flight checks):
    * Disk Space: Kiểm tra ổ cứng còn trống tối thiểu $1.1 \times File\_Size$ không.
    * Quota: Kiểm tra người dùng có còn đủ định mức dung lượng không.
    * Deduplication (Khử trùng): Đối chiếu Hash tổng trong Database. Nếu file đã tồn tại trên Server, báo thành công ngay lập tức (Instant Upload).
* Kết quả: BE trả về một Upload_Session_ID (hoặc Upload URL) duy nhất để định danh quá trình upload này.

2. Cơ chế Truyền tải: Byte-Range & Async Parallel
Đây là phần quan trọng nhất để đạt tốc độ cao và sự chính xác.
* Chia nhỏ (Chunking): FE dùng Blob.slice() chia file thành các mảnh (ví dụ 10MB/mảnh).
* Truyền tải song song (Async): FE mở cùng lúc 3-6 luồng (Promise) để đẩy các mảnh lên.
* Quản lý theo vị trí tuyệt đối (Byte-Range): Mỗi request không chỉ gửi mảnh mà phải kèm Header:
    * Content-Range: bytes START-END/TOTAL (Ví dụ: bytes 5000-10000/1000000000).
* BE - Ghi dữ liệu vào Slot: * BE sử dụng cơ chế Random Access File.
    * Khi nhận một mảnh, BE gọi lệnh seek(START) để di chuyển con trỏ ghi đến đúng vị trí byte trong file tổng và thực hiện ghi dữ liệu.
    * Lợi ích: Các mảnh đến trước hay sau (mảnh 11 đến trước mảnh 1) đều được đặt vào đúng "hốc" (slot) của nó mà không làm hỏng cấu trúc file.

3. Tính Vĩnh cửu (Idempotency) & Quản lý Trạng thái
Để hệ thống không bị "loạn" khi mạng chập chờn hoặc người dùng bấm nút gửi nhiều lần.
* Idempotency Key: Kết hợp Session_ID + Byte_Range.
    * Nếu BE nhận lại một dải byte đã có, lệnh seek và write đơn giản là ghi đè cùng một nội dung vào cùng một vị trí. Kết quả cuối cùng không đổi.
* Redis Bitset (Bảng đánh dấu):
    * BE quản lý trạng thái bằng chuỗi Bit trong Redis. Mỗi Bit tương ứng với 1 block dữ liệu.
    * Lệnh: SETBIT upload_123_bitset [chunk_index] 1.
    * Chống đếm trùng: Dù nhận mảnh 5 mười lần, Bit số 5 vẫn chỉ là 1. Không dùng biến đếm cộng dồn (count++) vì dễ bị sai lệch trong môi trường async.

4. Đối soát (Reconciliation) & Khôi phục (Resume)
Giải quyết triệt để vấn đề "FE gửi 11 mảnh nhưng BE mới nhận 10".
* API Check Status: Khi FE gửi hết (hoặc sau khi mất mạng quay lại), FE gửi một request hỏi: "Trạng thái file ID này thế nào?".
* BE phản hồi: BE quét Bitset và trả về các "lỗ hổng" (Gaps).
    * Ví dụ: "Tôi đã có byte 0-100, 200-500. Đang thiếu đoạn 101-199".
* FE xử lý: FE nhìn vào các khoảng trống và chỉ gửi bù đúng các mảnh bị thất lạc. Đây chính là cơ chế Resumable Upload của Google Drive.

5. Chốt sổ & Toàn vẹn dữ liệu (Finalize)
* Ghép file: Khi Bitset báo hiệu 100% các slot đã đầy, BE thực hiện bước cuối.
Tính năng	Mô tả		
Distributed Locking: Dùng Redis Lock để đảm bảo chỉ có duy nhất một luồng được quyền chạy hàm hoàn tất file, tránh việc nhiều request cùng kết thúc một lúc và đòi ghép file gây crash.	Verify Integrity: BE tính lại mã băm (SHA-256) của file vật lý trên đĩa cứng và so sánh với mã Hash mà FE gửi ở bước Handshake.	Khớp: Chuyển trạng thái sang COMPLETED và trả về URL file.	Lệch: Giữ lại các mảnh tạm để đối soát lại (hoặc yêu cầu FE gửi lại mảnh nghi ngờ).
6. Cấu hình S3 (MinIO / Floci-AWS)
Hệ thống hiện đã hỗ trợ đẩy file lên S3 sau khi hoàn tất upload cục bộ. Các tham số cấu hình trong `.env`:
- `S3_ENDPOINT`: URL của dịch vụ S3 (ví dụ: http://floci-aws:4566).
- `S3_ACCESS_KEY`: Access Key.
- `S3_SECRET_KEY`: Secret Key.
- `S3_BUCKET`: Tên bucket lưu trữ (mặc định: `uploads`).
- `S3_REGION`: Region (mặc định: `us-east-1`).

Worker sẽ tự động ưu tiên đọc file từ Shared Volume `/data/uploads`, nếu không thấy sẽ tải từ S3 để đảm bảo tính sẵn sàng cao.

7. Bảo mật & Authentication (JWT & RBAC)
Hệ thống được bảo vệ bởi lớp xác thực JWT và phân quyền người dùng:
- **Xác thực**: Người dùng phải đăng nhập để lấy JWT Token. Token này phải đính kèm vào Header `Authorization: Bearer <token>` cho mọi request API.
- **Phân quyền (RBAC)**: 
    - `Role`: Admin (Full quyền) và User (Quyền giới hạn).
    - `Permissions`: Các quyền cụ thể như `upload`, `download`, `convert`.
- **Backend Implementation**: Sử dụng middleware trong Fiber để verify Token và kiểm tra Permission trước khi xử lý request.

8. Giao diện Người dùng (Modern GUI)
Giao diện được thiết kế theo phong cách tối giản, tập trung vào trải nghiệm kéo thả:
- **Handshake**: Tự động thực hiện trước khi upload để đồng bộ hash và chunk size.
- **Resumable**: Hỗ trợ tiếp tục upload nếu gặp sự cố mạng bằng cách kiểm tra trạng thái bitset từ Redis.
- **Feedback**: Thông báo trạng thái thời gian thực và xử lý lỗi theo chuẩn `react-ui-patterns`.
