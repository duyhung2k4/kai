# kailet

Agent trên node của kai (vai trò giống kubelet). Hiện tại là một CLI nhỏ gọi trực tiếp
các hàm **CRI** của containerd qua gRPC: mỗi lệnh con minh họa một nhóm hàm CRI.

## Yêu cầu

- containerd đang chạy, với CRI plugin được bật (`ctr plugins ls | grep cri` hiện `ok`)
- Quyền root (để mở `/run/containerd/containerd.sock`)
- Go 1.26+

## Build

Chạy từ thư mục gốc của repo:

```bash
go build -o bin/kailet ./kailet
```

## Các lệnh

| Lệnh | Hàm CRI được gọi |
|---|---|
| `version` | `Version`, `Status` |
| `images` | `ListImages` |
| `pull <image>` | `PullImage` |
| `run <pod> <image> [cmd...]` | `PullImage`, `RunPodSandbox`, `CreateContainer`, `StartContainer` |
| `pods [-all]` | `ListPodSandbox` |
| `ps [-all]` | `ListContainers` |
| `inspect <pod>` | `PodSandboxStatus`, `ContainerStatus` |
| `exec <pod> <cmd...>` | `ExecSync` |
| `logs <pod>` | không gọi CRI: đọc file log mà runtime ghi ra |
| `rm <pod>` | `StopContainer`, `RemoveContainer`, `StopPodSandbox`, `RemovePodSandbox` |

Mặc định `pods` và `ps` chỉ hiện những gì demo tạo ra (có label `app.kai/managed=true`).
Thêm `-all` để xem mọi pod trong namespace `k8s.io` của containerd.

## Ví dụ

```bash
sudo ./bin/kailet version
sudo ./bin/kailet run web docker.io/library/busybox:1.36 sh -c 'while true; do date; sleep 1; done'
sudo ./bin/kailet pods
sudo ./bin/kailet ps
sudo ./bin/kailet inspect web
sudo ./bin/kailet exec web ps
sudo ./bin/kailet logs web
sudo ./bin/kailet rm web
```

## Những điểm cần biết

- **Mạng host:** máy chưa có CNI config trong `/etc/cni/net.d/` (`NetworkReady=false`),
  nên pod dùng `Network: NODE`. Vì vậy pod không có IP riêng và không đặt được hostname riêng.
- **cgroup:** containerd dùng `SystemdCgroup = true`, nên sandbox phải có
  `CgroupParent` dạng systemd slice (`kai.slice`). Thiếu trường này, runc báo lỗi
  `expected cgroupsPath to be of format "slice:prefix:name"`.
- **Namespace:** giá trị 0 của `NamespaceMode` là `POD`, nên bỏ trống trường `Pid`
  thì container dùng chung PID namespace với pause (PID 1 là `/pause`).
  Demo đặt rõ `Pid: CONTAINER` ở **cả** sandbox lẫn container, giống kubelet.
- **Log:** file log có định dạng CRI: `<thời gian> <stdout|stderr> <F|P> <nội dung>`.
  Lệnh `logs` bỏ phần tiền tố đi.
- Pod tạo qua CRI nằm trong namespace `k8s.io` của containerd:
  `sudo ctr -n k8s.io containers ls` sẽ thấy container `pause` và container app.
