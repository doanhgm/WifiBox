# WiFiBox

WiFiBox biến điện thoại Android thành nơi trao đổi tệp qua Wi‑Fi. Các thiết bị còn lại dùng trình duyệt.

## Cách dùng

1. Kết nối điện thoại Android và các thiết bị vào cùng mạng nội bộ. Máy tính có thể cắm Ethernet vào cùng router.
2. Mở WiFiBox trên Android, chọn **Bật chia sẻ**.
3. Nhập địa chỉ `http://…:8787` đang hiện trong WiFiBox vào trình duyệt trên máy tính, TV hoặc iPhone để gửi hoặc tải tệp.
4. Để gửi từ Android, bấm **Chọn tệp từ điện thoại**. Các thiết bị có thể bấm **Tải** hoặc **Mở** ở trang WiFiBox.
5. Để gửi về Android, chọn tệp rồi bấm **Gửi vào WiFiBox** trên trình duyệt. Tệp hiện ở **Mở kho tệp** trong app. Chọn tệp và **Lưu vào máy…** để xuất vào thư mục bạn muốn.
6. Khi dùng xong, bấm **Dừng chia sẻ**. Khởi động lại sau khi đổi mạng để lấy địa chỉ mới.

TV cần trình duyệt có thể truy cập địa chỉ nội bộ. Mở ảnh, nhạc và video tùy định dạng mà trình duyệt hỗ trợ. Gửi tệp từ TV cần trình duyệt có bộ chọn tệp. Một số mạng khách cô lập thiết bị, nên các máy trên mạng đó có thể không kết nối được với nhau.

WiFiBox truyền qua HTTP trong mạng nội bộ. Khi bật chia sẻ, thiết bị cùng mạng có thể gửi và tải tệp qua địa chỉ hiển thị trong app. Mỗi lượt gửi từ trình duyệt tối đa 20 GiB và còn phụ thuộc dung lượng trống trên điện thoại. Ứng dụng giữ một bản sao trong kho WiFiBox.

## Build

Cần Go 1.26+, Android NDK (đã build với r27d), Android SDK 34, JDK 17 và Gradle 8.4. Trên Linux, khai báo `ANDROID_NDK_HOME` rồi chạy:

```sh
bash android/build-native.sh
gradle -p android :app:assembleDebug
```

APK ở `android/app/build/outputs/apk/debug/app-debug.apk`. Cấu hình đóng gói có cả ARMv7 và ARM64, từ Android 7 trở lên.

Chạy `go test ./...` để kiểm tra kết nối trực tiếp, nhận và tải tệp, xử lý gửi bị ngắt và giữ các tệp trùng tên. Có thể chạy thử trang giao diện trên máy phát triển bằng `go run -buildvcs=false .`.
