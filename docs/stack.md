# TECHNICAL SPEC: 10GB FILE UPLOAD SYSTEM

## 1. Stack
- BE: Golang (Goroutines, os.File.WriteAt)
- State: Redis (Bitset, Distributed Lock)
- FE: Web Workers (SHA-256 Calculation)
- Storage: SSD with Random Access support.

## 2. Key Design Patterns
- **Byte-Range Logic:** Quản lý theo vị trí byte tuyệt đối thay vì số thứ tự mảnh.
- **Idempotency:** Đảm bảo ghi lại nhiều lần không hỏng dữ liệu.
- **Atomic State:** Redis Bitset làm nguồn sự thật duy nhất (Single Source of Truth) về tiến độ.
- **Resumability:** Cơ chế "Check Gaps" để gửi bù dữ liệu hổng.

## 3. Verification
- SHA-256 Hash đối soát cuối cùng sau khi lấp đầy 100% Slot.
