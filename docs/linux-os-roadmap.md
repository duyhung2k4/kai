# Lộ trình kiến thức hệ điều hành Linux cho container

> **Mục tiêu của lộ trình:** đủ hiểu để tự viết một container runtime (như runc) và xây một hệ thống điều phối container nhiều node (như Kubernetes).
> Đây không phải toàn bộ kiến thức về hệ điều hành, mà là **mọi thứ cần cho mục tiêu đó**.

Mỗi mảng gồm: mục tiêu, checklist kiến thức, lệnh và syscall cần biết, bài lab, và liên hệ với container.

---

## Tổng quan

| #  | Mảng                                    | Mức quan trọng |
|----|-----------------------------------------|----------------|
| 1  | Kernel, userspace và syscall            | Cao            |
| 2  | Process                                 | Rất cao        |
| 3  | Signal                                  | Cao            |
| 4  | File descriptor và I/O                  | Cao            |
| 5  | IPC (giao tiếp giữa process)            | Trung bình     |
| 6  | Filesystem                              | Cao            |
| 7  | Mount và storage                        | Rất cao        |
| 8  | User, quyền và capabilities             | Cao            |
| 9  | Namespace                               | Rất cao        |
| 10 | cgroup v2                               | Rất cao        |
| 11 | Bộ nhớ                                  | Trung bình     |
| 12 | Lập lịch CPU                            | Trung bình     |
| 13 | Mạng                                    | **Rất cao (khó nhất)** |
| 14 | Bảo mật: seccomp, LSM                   | Cao            |
| 15 | Init, systemd và daemon                 | Cao            |
| 16 | Gói phần mềm và cây thư mục             | Thấp           |
| 17 | Công cụ quan sát và debug               | Rất cao        |
| 18 | Bài tổng kết: tự viết container runtime | —              |

### Thứ tự học đề xuất

```
Giai đoạn 1 – Nền tảng:          1 Syscall → 2 Process → 3 Signal → 4 fd → 5 IPC → 6 Filesystem
Giai đoạn 2 – Hệ thống:          15 systemd → 16 Gói phần mềm → 17 Công cụ debug
Giai đoạn 3 – Cô lập, tài nguyên: 9 Namespace → 7 Mount → 10 cgroup → 11 Bộ nhớ → 12 CPU
Giai đoạn 4 – Mạng:              13 Mạng
Giai đoạn 5 – Bảo mật:           8 Quyền, capabilities → 14 Seccomp, LSM
Tổng kết:                        18 Tự viết container runtime
```

---

## 1. Kernel, userspace và syscall

**Mục tiêu:** hiểu ranh giới giữa chương trình và kernel, và cách chương trình nhờ kernel làm việc.

**Kiến thức**
- [ ] Process không tự truy cập phần cứng hay bộ nhớ của process khác, mà phải nhờ kernel
- [ ] Syscall là "cửa" duy nhất để vào kernel (`socket`, `bind`, `execve`, `clone`…)
- [ ] Kernel space và user space, chế độ CPU (ring 0 / ring 3)
- [ ] Cách một syscall diễn ra: thanh ghi, số syscall, `errno`
- [ ] libc (glibc, musl) là lớp bọc syscall. Go gọi syscall trực tiếp
- [ ] Kernel module (`modprobe overlay`, `br_netfilter`)
- [ ] Phiên bản kernel và tính năng phụ thuộc phiên bản (`uname -r`)

**Lệnh, syscall:** `strace`, `uname -a`, `lsmod`, `modprobe`, `man 2 <syscall>`

**Lab**
1. `strace -f -e trace=all ls` và đếm xem `ls` gọi bao nhiêu syscall.
2. `strace -c <lệnh>` để xem thống kê syscall.
3. Đọc `man 2 clone` và `man 2 execve`.

**Liên hệ container:** container **không có kernel riêng**. Mọi container dùng chung kernel của host. Runtime chỉ gọi syscall để tạo môi trường cô lập.

---

## 2. Process

**Mục tiêu:** hiểu process được sinh ra, sống, chết và được dọn dẹp thế nào.

**Kiến thức**
- [ ] PID, PPID, cây process (`ps -ef --forest`)
- [ ] `fork`, `clone` và các cờ `CLONE_*`
- [ ] `execve` thay ruột process, giữ nguyên PID
- [ ] Process mồ côi được kernel reparent
- [ ] Subreaper (`PR_SET_CHILD_SUBREAPER`)
- [ ] Zombie và `wait()`
- [ ] PID 1 của pid namespace chết thì cả namespace chết
- [ ] Trạng thái process: R, S, D, Z, T (`ps -o stat`)
- [ ] Thread và process (thread group, TID)
- [ ] Session, process group, controlling terminal (`setsid`)
- [ ] `/proc/<pid>/*`: `status`, `cmdline`, `environ`, `maps`, `limits`, `ns`, `cgroup`
- [ ] Biến môi trường và cách nó được truyền qua `execve`
- [ ] Giới hạn tài nguyên `rlimit` (`ulimit`, `prlimit`)

**Lệnh, syscall:** `ps`, `pstree`, `top`, `htop`, `pgrep`, `/proc`, `fork`, `clone`, `execve`, `wait4`, `prctl`

**Lab**
1. Tạo zombie: `bash -c 'sleep 1 & exec sleep 30'` rồi xem trạng thái `Z`.
2. Viết một chương trình nhỏ làm subreaper và quan sát việc nhận process mồ côi.
3. Đọc toàn bộ `/proc/self/status` và giải thích từng dòng.

**Liên hệ container:** container chỉ là **một process** có thêm namespace và cgroup. Shim là cha, app là PID 1 trong container.

---

## 3. Signal

**Mục tiêu:** hiểu cách dừng process đúng cách.

**Kiến thức**
- [ ] Signal là "tin nhắn số" do kernel chuyển tới process
- [ ] SIGTERM (15, bắt được) và SIGKILL (9, không bắt được)
- [ ] Exit code 128 + n (143, 137)
- [ ] SIGINT (Ctrl+C), SIGHUP (đóng terminal)
- [ ] SIGCHLD (con chết thì cha được báo), SIGSTOP/SIGCONT, SIGPIPE
- [ ] PID 1 bỏ qua signal không có handler
- [ ] Dừng tử tế: SIGTERM → chờ → SIGKILL
- [ ] Signal mask, signal handler, `sigaction`
- [ ] Chuyển tiếp signal trong init nhỏ (`tini`, `dumb-init`)
- [ ] `signalfd` và `pidfd`

**Lệnh:** `kill -l`, `kill -<SIG> <pid>`, `trap` trong bash, `grep Sig /proc/<pid>/status`

**Lab**
1. Viết script bash `trap 'echo bye; exit 0' TERM` và gửi SIGTERM vào.
2. Chạy một container `sleep infinity` và một container có `trap`, so sánh thời gian dừng.
3. Đọc `SigCgt` trong `/proc/<pid>/status` để xem process bắt những signal nào.

**Liên hệ container:** `docker stop`, `terminationGracePeriodSeconds` của Kubernetes, `docker run --init`.

---

## 4. File descriptor và I/O

**Mục tiêu:** hiểu "mọi thứ là file" và cách chương trình đọc ghi.

**Kiến thức**
- [ ] fd là con số trỏ tới tài nguyên đang mở (file, pipe, socket…)
- [ ] fd 0, 1, 2 là stdin, stdout, stderr
- [ ] `/proc/<pid>/fd`: symlink `socket:[inode]`, `pipe:[inode]`
- [ ] Bảng fd của process và bảng file mở của kernel
- [ ] `CLOEXEC`: fd tự đóng khi `execve`
- [ ] fd được kế thừa bởi process con
- [ ] `dup`, `dup2`: chuyển hướng stdout
- [ ] Blocking và non-blocking I/O
- [ ] epoll, eventfd
- [ ] Truyền fd qua Unix socket (`SCM_RIGHTS`)
- [ ] Giới hạn số fd (`RLIMIT_NOFILE`)

**Lệnh:** `ls -l /proc/<pid>/fd`, `lsof -p <pid>`, `cat /proc/<pid>/fdinfo/<fd>`

**Lab**
1. Viết chương trình truyền một fd từ process này sang process khác qua Unix socket.
2. Dùng `lsof` để xem mọi file một container đang mở.

**Liên hệ container:** shim giữ pipe stdout của container để ghi log. runc truyền init pipe cho `runc init` bằng fd.

---

## 5. IPC (giao tiếp giữa process)

**Mục tiêu:** biết các cách process nói chuyện với nhau và khi nào dùng cách nào.

**Kiến thức**
- [ ] Pipe
- [ ] FIFO (named pipe)
- [ ] Unix socket: `bind`, `listen`, `accept`, `connect`, file `.sock`
- [ ] socketpair
- [ ] Họ địa chỉ: `AF_UNIX`, `AF_INET`, `AF_INET6`, `AF_NETLINK`
- [ ] Protocol chạy trên socket: gRPC, ttrpc, HTTP
- [ ] Shared memory, message queue, semaphore
- [ ] `SO_PEERCRED`: lấy uid/pid của client
- [ ] Netlink: process nói chuyện với kernel (lệnh `ip`)
- [ ] D-Bus

**Lệnh:** `ss -xlp`, `ss -tlnp`, `ipcs`, `mkfifo`, `socat`

**Lab**
1. Viết một cặp server/client giao tiếp qua Unix socket.
2. Dùng `socat` để nói chuyện trực tiếp với `docker.sock`.
3. Viết server đọc `SO_PEERCRED` để biết client là user nào.

**Liên hệ container:** `containerd.sock`, `docker.sock`, ttrpc giữa containerd và shim, `exec.fifo` của runc.

---

## 6. Filesystem

**Mục tiêu:** hiểu file được tổ chức và lưu trữ thế nào.

**Kiến thức**
- [ ] Inode: file thật là inode, tên chỉ là đường dẫn trỏ tới
- [ ] Loại file: `-` thường, `d` thư mục, `l` symlink, `s` socket, `p` pipe, `c`/`b` thiết bị
- [ ] VFS: lớp chung cho mọi loại filesystem
- [ ] Hard link và symlink
- [ ] Filesystem ảo: procfs, sysfs, tmpfs
- [ ] ext4, xfs, btrfs: khác nhau thế nào
- [ ] Page cache và `sync`
- [ ] Xóa file đang mở (`(deleted)` trong `/proc/<pid>/fd`)
- [ ] Inotify: theo dõi thay đổi file

**Lệnh:** `stat`, `ls -i`, `df -h`, `df -i`, `findmnt`, `file`, `inotifywait`

**Lab**
1. Tạo hard link và symlink, so sánh inode bằng `ls -i`.
2. Mở một file, xóa nó, rồi đọc lại qua `/proc/<pid>/fd`.

**Liên hệ container:** rootfs, layer của image, `/proc` và `/sys` trong container.

---

## 7. Mount và storage

**Mục tiêu:** hiểu cách container có filesystem riêng.

**Kiến thức**
- [ ] Mount là "gắn" một filesystem vào một thư mục
- [ ] Bind mount: gắn một thư mục vào chỗ khác
- [ ] Mount propagation: private, shared, slave
- [ ] tmpfs: filesystem trong RAM
- [ ] **overlayfs**: lowerdir, upperdir, workdir, merged. Đây là cách layer của image xếp chồng
- [ ] `chroot` và `pivot_root`
- [ ] Read-only mount, `noexec`, `nosuid`, `nodev`
- [ ] Loop device: mount một file như một ổ đĩa
- [ ] Block device, phân vùng, LVM (cơ bản)
- [ ] NFS: storage qua mạng

**Lệnh, syscall:** `mount`, `umount`, `findmnt`, `/proc/self/mountinfo`, `mount --bind`, `mount -t overlay`, `losetup`, `mount(2)`, `pivot_root(2)`

**Lab**
1. Tự dựng overlayfs từ 2 thư mục lower, ghi file vào merged rồi xem nó nằm ở upper.
2. Bind mount một thư mục của host vào rootfs của một container runc qua `config.json`.
3. Dùng `unshare --mount` rồi `pivot_root` vào một rootfs Alpine bằng tay.

**Liên hệ container:** snapshot của containerd là overlayfs. Volume, Secret, ConfigMap đều là mount. StorageClass dựa vào phần này.

---

## 8. User, quyền và capabilities

**Mục tiêu:** hiểu ai được làm gì.

**Kiến thức**
- [ ] root và user thường
- [ ] UID, GID, `/etc/passwd`, `/etc/group`
- [ ] Quyền file `rwx`, quyền truy cập socket
- [ ] setuid, setgid, sticky bit
- [ ] **Capabilities**: chia quyền root thành mảnh nhỏ (`CAP_NET_ADMIN`, `CAP_SYS_ADMIN`…)
- [ ] Các bộ capability: bounding, effective, permitted, inheritable, ambient
- [ ] `no_new_privs`
- [ ] ACL

**Lệnh:** `id`, `chmod`, `chown`, `getcap`, `setcap`, `capsh --print`, `grep Cap /proc/<pid>/status`

**Lab**
1. So sánh `Cap*` trong `/proc/<pid>/status` của process thường và của container.
2. Dùng `setcap cap_net_bind_service` để một user thường mở được port 80.

**Liên hệ container:** `process.capabilities` trong `config.json`. Container privileged nguy hiểm vì có đủ mọi capability. Ai truy cập được `docker.sock` coi như có quyền root.

---

## 9. Namespace

**Mục tiêu:** hiểu **cô lập**, nền tảng của container.

**Kiến thức**
- [ ] Namespace là gì, xem bằng `/proc/<pid>/ns`
- [ ] Tạo mới (`unshare`/`clone`) và tham gia (`setns`)
- [ ] Vì sao `setns` vào một số namespace không làm được với process đa luồng
- [ ] **pid**: PID 1 riêng, chết là cả namespace chết
- [ ] **mnt**: bảng mount riêng
- [ ] **net**: interface, IP, route, firewall riêng
- [ ] **uts**: hostname riêng
- [ ] **ipc**: shared memory, message queue riêng
- [ ] **user**: uid 0 trong container là uid thường ngoài host (rootless)
- [ ] **cgroup**: cây cgroup riêng
- [ ] **time**: đồng hồ riêng
- [ ] Giữ namespace sống bằng bind mount file `/proc/<pid>/ns/*`

**Lệnh, syscall:** `unshare`, `nsenter`, `lsns`, `ip netns`, `clone(2)`, `unshare(2)`, `setns(2)`

**Lab**
1. `unshare --pid --fork --mount-proc` rồi kill PID 1 và quan sát mọi process con biến mất.
2. `unshare --uts` rồi đổi hostname, kiểm tra host không bị đổi.
3. `unshare --user --map-root-user`: thành "root" mà không cần quyền root thật.
4. `lsns` để liệt kê mọi namespace trên máy, đối chiếu với các container đang chạy.

**Liên hệ container:** `linux.namespaces` trong `config.json`. Các container trong một Pod dùng chung namespace với container `pause`.

---

## 10. cgroup v2

**Mục tiêu:** hiểu cách **giới hạn tài nguyên**.

**Kiến thức**
- [ ] cgroup là gì, cây cgroup v2 trong `/sys/fs/cgroup`
- [ ] Controller: `cpu`, `memory`, `io`, `pids`, `cpuset`
- [ ] `memory.max`, `memory.current`, `memory.events` (OOM)
- [ ] `cpu.max` (quota/period), `cpu.weight`
- [ ] `pids.max`: chặn fork bomb
- [ ] OOM killer: chọn process nào để giết, `oom_score_adj`
- [ ] Cgroup driver: `systemd` và `cgroupfs`
- [ ] systemd slice và scope, `Delegate=yes`
- [ ] PSI (pressure stall information)

**Lệnh:** `cat /proc/<pid>/cgroup`, `systemd-cgls`, `systemd-cgtop`, `ls /sys/fs/cgroup`

**Lab**
1. Tạo cgroup bằng tay: `mkdir /sys/fs/cgroup/demo`, ghi `memory.max`, đưa PID vào `cgroup.procs`, chạy chương trình ăn RAM và xem OOM.
2. Giới hạn CPU 20% và xem bằng `top`.
3. Tìm cgroup của một container và đọc `memory.current`.

**Liên hệ container:** `linux.resources` trong `config.json`, `resources.limits` của Pod, exit code 137 khi OOM, scheduler chọn node theo tài nguyên.

---

## 11. Bộ nhớ

**Kiến thức**
- [ ] Virtual memory, page, page table
- [ ] RSS, VSZ, shared memory: đọc đúng số liệu RAM
- [ ] `mmap`, page cache, file-backed và anonymous memory
- [ ] Swap và tại sao Kubernetes thường tắt swap
- [ ] Overcommit, OOM
- [ ] `/proc/meminfo`, `/proc/<pid>/smaps`

**Lệnh:** `free -h`, `vmstat`, `/proc/meminfo`, `pmap`

**Lab:** chạy chương trình cấp phát RAM tăng dần, theo dõi `free` và `memory.current` của cgroup.

**Liên hệ container:** request và limit RAM, OOMKilled, tính tài nguyên khi lập lịch.

---

## 12. Lập lịch CPU

**Kiến thức**
- [ ] Scheduler CFS/EEVDF, time slice
- [ ] `nice`, priority
- [ ] Load average
- [ ] CPU affinity, `cpuset`
- [ ] Throttling khi chạm `cpu.max`

**Lệnh:** `top`, `nice`, `taskset`, `cat /proc/loadavg`, `cpu.stat` trong cgroup

**Lab:** giới hạn CPU một container rồi xem `nr_throttled` trong `cpu.stat`.

**Liên hệ container:** CPU request/limit, lập lịch Pod lên node.

---

## 13. Mạng

**Mục tiêu:** hiểu cách container có IP và nói chuyện được với nhau trên nhiều node. Đây là mảng khó nhất.

**Kiến thức nền**
- [ ] Mô hình TCP/IP: L2 (Ethernet, MAC), L3 (IP, route), L4 (TCP, UDP)
- [ ] IP:port, loopback `lo`, `127.0.0.1`
- [ ] Subnet, CIDR (`10.244.1.0/24`)
- [ ] ARP
- [ ] Bảng route, default gateway (`ip route`)
- [ ] TCP handshake, trạng thái kết nối (LISTEN, ESTAB, TIME_WAIT)

**Mạng ảo trong kernel**
- [ ] Network namespace
- [ ] **veth pair**: "dây cáp ảo" nối hai namespace
- [ ] **Linux bridge**: "switch ảo"
- [ ] **VXLAN**: bọc gói L2 trong UDP để nối các node qua mạng
- [ ] Route giữa các node (kiểu host-gw)
- [ ] IP forwarding (`net.ipv4.ip_forward`)

**Firewall và NAT**
- [ ] netfilter: các hook PREROUTING, INPUT, FORWARD, OUTPUT, POSTROUTING
- [ ] **nftables** (và iptables cũ): table, chain, rule, set
- [ ] NAT: SNAT, MASQUERADE (container ra Internet), DNAT (Service → Pod)
- [ ] conntrack: theo dõi kết nối
- [ ] Cân bằng tải bằng nftables (cách làm Service)

**DNS**
- [ ] `/etc/resolv.conf`, `search`, `ndots`
- [ ] Cách một DNS server trả lời

**CNI**
- [ ] CNI là gì: chương trình được gọi với JSON trên stdin
- [ ] Plugin `bridge`, `host-local`, `loopback`, `portmap`

**Lệnh:** `ip addr`, `ip link`, `ip route`, `ip netns`, `ip neigh`, `bridge`, `nft list ruleset`, `iptables -L -t nat`, `conntrack -L`, `tcpdump`, `ss`, `dig`, `nslookup`

**Lab** (làm theo thứ tự)
1. Tạo 2 network namespace, nối bằng veth, gán IP, cho ping nhau.
2. Thêm bridge, nối 3 namespace qua bridge.
3. Bật `ip_forward` + MASQUERADE để namespace ra được Internet.
4. Làm "Service" bằng nftables DNAT: IP ảo `10.96.0.10` chia tải sang 2 namespace.
5. Chặn traffic giữa 2 namespace bằng nftables (giống NetworkPolicy).
6. Dựng 2 "node" (2 container privileged) và nối mạng container giữa chúng bằng route, rồi bằng VXLAN.
7. Chạy plugin CNI `bridge` bằng tay với file JSON.

**Liên hệ container:** toàn bộ Pod network, Service, NetworkPolicy và DNS nội bộ.

---

## 14. Bảo mật: seccomp và LSM

**Kiến thức**
- [ ] Seccomp filter: chặn syscall theo danh sách (BPF)
- [ ] Profile seccomp mặc định của Docker
- [ ] AppArmor và SELinux (LSM)
- [ ] `no_new_privs`
- [ ] Masked paths, readonly paths (`/proc/kcore`, `/proc/sys`)
- [ ] Các lỗ hổng container escape điển hình (ví dụ CVE-2019-5736 của runc)
- [ ] Rootless container

**Lệnh:** `grep Seccomp /proc/<pid>/status`, `aa-status`, `getenforce`

**Lab:** chạy container với seccomp profile chặn `mkdir` rồi thử tạo thư mục.

**Liên hệ container:** `linux.seccomp` trong `config.json`, `securityContext` của Pod.

---

## 15. Init, systemd và daemon

**Kiến thức**
- [ ] Daemon là gì, quy ước tên đuôi `d`
- [ ] systemd là PID 1, quản lý daemon
- [ ] Quá trình boot: firmware → bootloader → kernel → initramfs → systemd
- [ ] File unit: `[Unit]`, `[Service]`, `[Install]`
- [ ] `Restart=`, `KillMode=`, `Type=notify`, `Delegate=yes`
- [ ] `systemctl start/stop/enable/status`, `journalctl`
- [ ] `/usr/lib/systemd/system` và `/etc/systemd/system`
- [ ] Target (`multi-user.target`), thứ tự và phụ thuộc giữa các unit
- [ ] Socket activation
- [ ] Timer (thay cron)
- [ ] Drop-in override (`systemctl edit`)

**Lab:** viết một file `.service` cho một chương trình của bạn, bật nó, kill thử và xem systemd khởi động lại.

**Liên hệ container:** containerd và kubelet đều là systemd service trên node.

---

## 16. Gói phần mềm và cây thư mục

**Kiến thức**
- [ ] Cây thư mục FHS: `/usr`, `/etc`, `/var`, `/run`, `/proc`, `/sys`, `/dev`, `/opt`
- [ ] apt (tải, phụ thuộc) và dpkg (cài, ghi sổ)
- [ ] Cấu trúc `.deb`: `control.tar` + `data.tar`
- [ ] Script `preinst`, `postinst`, `prerm`, `postrm`
- [ ] `/var/lib/dpkg`
- [ ] Repo, khóa GPG, `sources.list`
- [ ] Thư viện dùng chung (`.so`), `ldd`, liên kết tĩnh và động

**Lệnh:** `dpkg -L`, `dpkg -S`, `dpkg-deb -I/-c`, `apt-cache policy`, `ldd`

**Lab:** mở một file `.deb` trong `/var/cache/apt/archives`, xem script và danh sách file của nó.

**Liên hệ container:** cách containerd, runc được cài lên node.

---

## 17. Công cụ quan sát và debug

| Công cụ | Dùng để |
|---|---|
| `strace` | Theo dõi syscall |
| `ps`, `pstree`, `/proc` | Xem process |
| `ss` | Xem socket |
| `lsof` | Xem file đang mở |
| `nsenter` | Vào namespace của process |
| `lsns` | Xem namespace |
| `findmnt` | Xem mount |
| `ip`, `bridge` | Xem và cấu hình mạng |
| `nft`, `iptables` | Xem firewall |
| `tcpdump` | Bắt gói tin |
| `systemd-cgls`, `systemd-cgtop` | Xem cgroup |
| `perf` | Đo hiệu năng |
| `bpftrace` / eBPF | Theo dõi kernel nâng cao |

---

## 18. Bài tổng kết: tự viết container runtime mini

Khi xong các mục 7, 9, 10, 13, hãy viết một chương trình (khoảng 200–400 dòng Go) làm được:

- [ ] Đọc một `config.json` đơn giản (args, env, hostname, giới hạn RAM)
- [ ] Tạo process mới với namespace pid, mnt, uts, ipc, net
- [ ] Re-exec chính nó (giống `runc init`)
- [ ] Mount `/proc`, `/dev` (tmpfs), bind mount volume
- [ ] `pivot_root` vào rootfs Alpine
- [ ] Tạo cgroup v2, đặt `memory.max` và `pids.max`
- [ ] Tạo veth + bridge để container có IP
- [ ] Drop capabilities
- [ ] `execve` sang process của người dùng
- [ ] So sánh với `runc` bằng `strace`

---

## Tài liệu tham khảo chuẩn

- **man pages**: `man 7 namespaces`, `man 7 cgroups`, `man 7 capabilities`, `man 7 signal`, `man 7 unix`, `man 2 clone`, `man 2 mount`, `man 2 pivot_root`, `man 8 ip`, `man 8 nft`
- **Kernel docs**: https://docs.kernel.org (mục cgroup-v2, filesystems/overlayfs, networking)
- **OCI Runtime Spec**: https://github.com/opencontainers/runtime-spec
- **runc source** (`libcontainer/`): https://github.com/opencontainers/runc
- **containerd docs**: https://github.com/containerd/containerd/tree/main/docs
- **CNI spec**: https://github.com/containernetworking/cni/blob/main/SPEC.md
- Sách *The Linux Programming Interface* (Michael Kerrisk): tài liệu chuẩn nhất về syscall, process, signal, IPC, filesystem
