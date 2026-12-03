# Lộ trình kiến thức hệ phân tán cho hệ thống điều phối container

> **Mục tiêu của lộ trình:** đủ hiểu để tự xây một hệ thống điều phối container nhiều node (như Kubernetes): control plane, lưu trạng thái, controller, scheduler và agent trên node.
> Lộ trình này là **nửa còn lại** của [linux-os-roadmap.md](linux-os-roadmap.md). Lộ trình Linux dạy cách chạy container trên **một node**, còn lộ trình này dạy cách điều phối **nhiều node**.

Mỗi mảng gồm: mục tiêu, checklist kiến thức, công cụ và khái niệm cần biết, bài lab, và liên hệ với Kubernetes.

---

## Tổng quan

| #  | Mảng                                          | Mức quan trọng |
|----|-----------------------------------------------|----------------|
| 1  | Go cho lập trình hệ thống                     | Rất cao        |
| 2  | RPC và giao tiếp qua mạng                     | Cao            |
| 3  | Nền tảng hệ phân tán                          | Rất cao        |
| 4  | Lưu trữ: WAL, B+tree, MVCC                    | Cao            |
| 5  | Đồng thuận: Raft                              | **Rất cao (khó nhất)** |
| 6  | etcd                                          | Rất cao        |
| 7  | Thiết kế API khai báo (declarative)           | Rất cao        |
| 8  | Watch, cache và informer                      | Rất cao        |
| 9  | Controller và reconcile loop                  | Rất cao        |
| 10 | Scheduler                                     | Cao            |
| 11 | Agent trên node (kiểu kubelet)                | Rất cao        |
| 12 | Service discovery và mạng cluster             | Cao            |
| 13 | Bảo mật: PKI, xác thực, phân quyền            | Cao            |
| 14 | Quan sát: log, metric, trace, event           | Trung bình     |
| 15 | Kiểm thử hệ phân tán                          | Cao            |
| 16 | Vận hành: nâng cấp, sao lưu, tương thích      | Trung bình     |
| 17 | Bài tổng kết: tự viết orchestrator mini       | —              |

### Thứ tự học đề xuất

```
Giai đoạn 1 – Nền tảng:           1 Go → 2 RPC → 3 Nền tảng hệ phân tán
Giai đoạn 2 – Trạng thái:          4 Lưu trữ → 5 Raft → 6 etcd
Giai đoạn 3 – Control plane:       7 API → 8 Watch → 9 Controller → 10 Scheduler
Giai đoạn 4 – Data plane:          11 Agent trên node → 12 Mạng cluster
Giai đoạn 5 – Chất lượng:          13 Bảo mật → 14 Quan sát → 15 Kiểm thử → 16 Vận hành
Tổng kết:                          17 Tự viết orchestrator mini
```

> **Điều kiện trước:** nên xong ít nhất giai đoạn 1 và 3 của lộ trình Linux (process, signal, namespace, cgroup) trước giai đoạn 4 ở đây.

---

## 1. Go cho lập trình hệ thống

**Mục tiêu:** viết được chương trình chạy lâu, đồng thời, dừng sạch sẽ và không rò rỉ goroutine.

**Kiến thức**
- [ ] Goroutine, channel, `select`
- [ ] `sync.Mutex`, `RWMutex`, `WaitGroup`, `Once`, `sync/atomic`
- [ ] `context.Context`: hủy, deadline, truyền giá trị theo request
- [ ] `errgroup`: chạy nhiều goroutine và gom lỗi
- [ ] Dừng sạch sẽ: bắt SIGTERM, hủy context, chờ goroutine kết thúc
- [ ] Rò rỉ goroutine và cách phát hiện
- [ ] Data race và race detector (`go test -race`)
- [ ] Interface, embedding, generics
- [ ] Xử lý lỗi: `errors.Is`, `errors.As`, bọc lỗi bằng `%w`
- [ ] Ticker, timer, backoff
- [ ] `encoding/json`, struct tag
- [ ] Module, workspace, cấu trúc project (`cmd/`, `pkg/`, `internal/`)
- [ ] Testing: table test, `httptest`, fake và mock
- [ ] `pprof`: profile CPU, heap, goroutine

**Công cụ:** `go test -race`, `go vet`, `staticcheck`, `golangci-lint`, `pprof`, `dlv`

**Lab**
1. Viết worker pool N goroutine xử lý job từ channel, dừng sạch khi nhận SIGTERM.
2. Cố tình tạo data race, bắt nó bằng `-race`, rồi sửa.
3. Tạo một goroutine rò rỉ, tìm ra nó bằng `pprof` goroutine.

**Liên hệ Kubernetes:** toàn bộ Kubernetes, etcd, containerd và runc đều viết bằng Go. `context` có mặt trong gần như mọi hàm.

---

## 2. RPC và giao tiếp qua mạng

**Mục tiêu:** cho các thành phần nói chuyện với nhau một cách đáng tin cậy.

**Kiến thức**
- [ ] HTTP/1.1 và HTTP/2: keep-alive, multiplexing, stream
- [ ] REST: resource, method, status code, idempotent method
- [ ] Protobuf: định nghĩa message, tương thích ngược khi thêm hoặc bỏ field
- [ ] gRPC: unary, server streaming, client streaming, bidirectional
- [ ] Deadline và hủy request lan truyền qua nhiều service
- [ ] Retry với exponential backoff và jitter
- [ ] Idempotency key: retry mà không làm hai lần
- [ ] Timeout ở mọi tầng: dial, request, idle
- [ ] Long polling, streaming và chunked response
- [ ] TLS, mTLS
- [ ] Load balancing phía client và phía server
- [ ] Circuit breaker, rate limit

**Công cụ:** `curl -v`, `grpcurl`, `protoc`, `buf`, `tcpdump`, `wireshark`

**Lab**
1. Viết service gRPC có streaming: server đẩy sự kiện liên tục cho client.
2. Thêm retry với backoff và jitter, kiểm thử bằng một server cố tình trả lỗi 50% số lần.
3. Đặt deadline ở client, quan sát server nhận được hủy qua `ctx.Done()`.

**Liên hệ Kubernetes:** API server nói HTTP/REST và hỗ trợ watch qua streaming. kubelet nói gRPC với container runtime qua CRI. etcd dùng gRPC.

---

## 3. Nền tảng hệ phân tán

**Mục tiêu:** hiểu vì sao hệ thống nhiều máy khó, và các khái niệm dùng để nói về độ khó đó.

**Kiến thức**
- [ ] Partial failure: một phần hỏng, phần còn lại vẫn chạy
- [ ] Mạng không tin cậy: mất gói, trễ, lặp, đảo thứ tự, phân mảnh mạng (partition)
- [ ] Không phân biệt được "máy chết" với "máy chậm"
- [ ] Mô hình lỗi: crash-stop, crash-recovery, Byzantine
- [ ] Đồng bộ và bất đồng bộ (mô hình hệ thống)
- [ ] Đồng hồ vật lý, lệch giờ, NTP, vì sao không tin được thời gian
- [ ] Lamport clock, vector clock, quan hệ happened-before
- [ ] Mô hình nhất quán: linearizable, sequential, causal, eventual
- [ ] CAP và PACELC
- [ ] Quorum: vì sao cần đa số (N/2 + 1)
- [ ] Ngữ nghĩa giao nhận: at-most-once, at-least-once, "exactly-once" thật ra là gì
- [ ] Idempotency
- [ ] Heartbeat, timeout, phát hiện lỗi
- [ ] Lease: quyền có thời hạn
- [ ] Split brain và fencing token
- [ ] Kết quả FLP (vì sao đồng thuận cần timeout)

**Đọc:** *Designing Data-Intensive Applications* chương 5, 8, 9

**Lab**
1. Viết 3 process gửi tin cho nhau với Lamport clock, in thứ tự sự kiện.
2. Mô phỏng split brain: 2 node cùng nghĩ mình là leader vì lease hết hạn, rồi sửa bằng fencing token.

**Liên hệ Kubernetes:** Node lease để phát hiện node chết. Leader election cho controller-manager và scheduler. API server cung cấp đọc linearizable nhờ etcd.

---

## 4. Lưu trữ: WAL, B+tree, MVCC

**Mục tiêu:** hiểu một kho key-value bền vững lưu dữ liệu xuống đĩa thế nào.

**Kiến thức**
- [ ] Write-ahead log (WAL): ghi log trước, áp dụng sau
- [ ] `fsync` và vì sao bỏ nó là mất dữ liệu (liên hệ page cache ở lộ trình Linux mục 6)
- [ ] Snapshot và compaction log
- [ ] B+tree (bbolt) và LSM tree (RocksDB, Pebble): đánh đổi đọc và ghi
- [ ] MVCC: giữ nhiều phiên bản, đọc không chặn ghi
- [ ] Revision toàn cục tăng dần
- [ ] Transaction: compare-and-swap
- [ ] Compaction phiên bản cũ, phân mảnh và defrag
- [ ] Crash recovery: đọc lại WAL khi khởi động

**Lab**
1. Viết một KV store nhỏ: map trong RAM + WAL trên đĩa, kill -9 rồi khởi động lại không mất dữ liệu.
2. Thêm MVCC: mỗi lần ghi tăng revision, cho phép đọc giá trị tại một revision cũ.
3. Thêm thao tác `CompareAndSwap(key, expectedRevision, value)`.

**Liên hệ Kubernetes:** etcd dùng WAL + bbolt + MVCC. `resourceVersion` của mọi object chính là revision của etcd.

---

## 5. Đồng thuận: Raft

**Mục tiêu:** hiểu cách nhiều máy đồng ý về một chuỗi lệnh dù có máy chết hoặc mạng bị chia cắt. Đây là mảng khó nhất.

**Kiến thức**
- [ ] Replicated state machine: cùng log, cùng thứ tự thì cùng trạng thái
- [ ] Vai trò: follower, candidate, leader
- [ ] Term: "nhiệm kỳ" đánh số tăng dần
- [ ] Bầu leader: election timeout ngẫu nhiên, `RequestVote`
- [ ] Nhân bản log: `AppendEntries`, heartbeat
- [ ] Commit index: entry được commit khi đa số đã ghi
- [ ] An toàn: leader completeness, log matching
- [ ] Khi follower có log lệch: leader ghi đè
- [ ] Snapshot và `InstallSnapshot`
- [ ] Thay đổi thành viên (joint consensus, thêm từng node một)
- [ ] Learner (non-voting member)
- [ ] Pre-vote và check quorum: tránh node bị cô lập làm rối cluster
- [ ] Đọc linearizable: ReadIndex, lease read
- [ ] Vì sao cluster nên có số node lẻ (3, 5)
- [ ] Paxos ở mức ý tưởng, so sánh với Raft

**Đọc:** bài báo *In Search of an Understandable Consensus Algorithm* (Raft), trang https://raft.github.io (có mô phỏng trực quan)

**Lab** (làm theo thứ tự, theo khung của MIT 6.5840)
1. Cài đặt bầu leader. Kiểm thử: kill leader, leader mới xuất hiện trong vài giây.
2. Cài đặt nhân bản log. Kiểm thử: ghi 100 lệnh, mọi node có cùng log.
3. Cài đặt lưu trạng thái bền vững (term, votedFor, log). Kiểm thử: khởi động lại cả cluster.
4. Cài đặt snapshot.
5. Xây KV store của mục 4 trên Raft vừa viết.
6. Chia cắt mạng giả lập: tách leader khỏi đa số và kiểm tra không có hai leader cùng commit.

**Liên hệ Kubernetes:** etcd dùng thư viện `etcd-io/raft`. Mất đa số node etcd thì cả cluster Kubernetes chỉ còn đọc được (hoặc ngừng).

---

## 6. etcd

**Mục tiêu:** dùng etcd thành thạo như "bộ não" lưu trạng thái của cluster.

**Kiến thức**
- [ ] Mô hình dữ liệu: key phẳng, prefix, revision, `create_revision`, `mod_revision`, `version`
- [ ] API: Put, Get, Delete, Range theo prefix
- [ ] Txn: if/then/else, compare theo revision
- [ ] Watch: theo key hoặc prefix, từ một revision cụ thể
- [ ] Watch bị compacted: lỗi khi revision cũ đã bị dọn
- [ ] Lease: TTL, KeepAlive, key tự xóa khi lease hết
- [ ] Bầu leader và khóa phân tán bằng `concurrency` package
- [ ] Giới hạn: kích thước request, kích thước DB, vì sao không lưu dữ liệu lớn
- [ ] Vận hành: snapshot, restore, defrag, compaction, thêm/bớt member
- [ ] TLS giữa client và server, giữa các peer

**Lệnh:** `etcdctl put/get/watch/txn/lease`, `etcdctl endpoint status`, `etcdctl member list`, `etcdctl snapshot save/restore`, `etcdctl defrag`

**Lab**
1. Dựng cluster etcd 3 node bằng Docker hoặc 3 process local.
2. `etcdctl watch --prefix /demo/` ở một terminal, ghi key ở terminal khác.
3. Viết chương trình Go bầu leader qua etcd, chạy 3 bản, kill leader và xem bản khác lên thay.
4. Kill 2 trên 3 node và quan sát cluster ngừng nhận ghi.
5. Snapshot, xóa dữ liệu, restore lại.

**Liên hệ Kubernetes:** mọi object nằm ở `/registry/<resource>/<namespace>/<name>` trong etcd. Chỉ API server nói chuyện trực tiếp với etcd.

---

## 7. Thiết kế API khai báo (declarative)

**Mục tiêu:** thiết kế API mà người dùng mô tả **trạng thái mong muốn**, hệ thống tự làm cho nó thành hiện thực.

**Kiến thức**
- [ ] Mệnh lệnh (imperative) và khai báo (declarative)
- [ ] Object gồm `metadata`, `spec` (mong muốn), `status` (thực tế)
- [ ] Group, version, kind, resource (GVK, GVR)
- [ ] Namespace và object phạm vi cluster
- [ ] `resourceVersion`: optimistic concurrency, lỗi 409 Conflict
- [ ] `generation` và `observedGeneration`
- [ ] Subresource `status`, `scale`
- [ ] Label, selector, annotation
- [ ] `ownerReferences` và garbage collection theo cascade
- [ ] Finalizer: chặn xóa cho tới khi dọn xong
- [ ] Update, patch (JSON patch, merge patch, strategic merge), server-side apply
- [ ] Validation, defaulting, admission
- [ ] Phiên bản API (v1alpha1 → v1beta1 → v1) và conversion
- [ ] CRD: mở rộng API bằng resource tự định nghĩa

**Lệnh:** `kubectl get -o yaml`, `kubectl explain`, `kubectl api-resources`, `kubectl get --raw /apis`, `kubectl apply --server-side`

**Lab**
1. Viết một API server nhỏ bằng Go lưu object vào etcd, có `spec`/`status` và `resourceVersion`.
2. Cho 2 client cùng cập nhật một object, kiểm tra một bên nhận 409 Conflict.
3. Cài đặt finalizer: xóa object chỉ đặt `deletionTimestamp`, object biến mất khi finalizer được gỡ.
4. Tạo một CRD trên cluster thật (kind hoặc k3d) và thao tác với nó bằng `kubectl`.

**Liên hệ Kubernetes:** đây chính là kube-apiserver. Mọi thứ trong Kubernetes đều là object qua API này.

---

## 8. Watch, cache và informer

**Mục tiêu:** để hàng nghìn thành phần theo dõi trạng thái mà không làm sập API server.

**Kiến thức**
- [ ] List rồi Watch từ `resourceVersion` của lần List
- [ ] Sự kiện: ADDED, MODIFIED, DELETED, BOOKMARK
- [ ] Lỗi 410 Gone: revision quá cũ, phải List lại
- [ ] Watch cache ở API server: không để mọi client watch thẳng etcd
- [ ] Reflector: List + Watch + tự kết nối lại
- [ ] DeltaFIFO và Indexer (cache cục bộ có chỉ mục)
- [ ] Informer và SharedInformer: một watch dùng chung cho nhiều controller
- [ ] Resync định kỳ
- [ ] Lister: đọc từ cache thay vì gọi API
- [ ] Cache có thể cũ: không bao giờ tin cache là mới nhất tuyệt đối
- [ ] Phân trang List (`limit`, `continue`)

**Lab**
1. Viết reflector tối giản: List, Watch, tự Watch lại khi mất kết nối, List lại khi gặp 410.
2. Dùng `client-go` tạo SharedInformer cho Pod, in mọi sự kiện.
3. Đo số kết nối watch tới API server khi dùng informer riêng và informer chung.

**Liên hệ Kubernetes:** mọi controller, scheduler và kubelet đều dùng informer. Đây là lý do Kubernetes mở rộng được tới hàng nghìn node.

---

## 9. Controller và reconcile loop

**Mục tiêu:** viết thành phần tự động đưa trạng thái thực tế về trạng thái mong muốn, và vẫn đúng khi có lỗi.

**Kiến thức**
- [ ] Reconcile loop: quan sát → so sánh → hành động
- [ ] Level-triggered và edge-triggered: vì sao Kubernetes chọn level-triggered
- [ ] Reconcile phải idempotent: chạy lại bao nhiêu lần cũng ra cùng kết quả
- [ ] Workqueue: gộp key trùng, retry với rate limit, không xử lý một key song song
- [ ] Requeue sau một khoảng thời gian
- [ ] Ghi `status` và `conditions`
- [ ] Theo dõi object con qua `ownerReferences`
- [ ] Expectations: tránh tạo trùng khi cache còn cũ
- [ ] Leader election: chỉ một bản controller hoạt động
- [ ] Event: ghi lại việc controller đã làm
- [ ] Mẫu operator: controller cho ứng dụng có trạng thái

**Công cụ:** `client-go`, `controller-runtime`, `kubebuilder`

**Lab**
1. Viết controller ReplicaSet tối giản: giữ đúng N Pod theo label, xóa bớt hoặc tạo thêm.
2. Xóa Pod bằng tay, xem controller tạo lại.
3. Chạy 2 bản controller với leader election, kill bản đang làm leader.
4. Dùng kubebuilder viết operator cho một CRD tự định nghĩa (ví dụ `Website` tạo Deployment + Service).

**Liên hệ Kubernetes:** Deployment, ReplicaSet, Job, StatefulSet, garbage collector, node lifecycle đều là controller trong kube-controller-manager.

---

## 10. Scheduler

**Mục tiêu:** chọn node phù hợp cho mỗi workload.

**Kiến thức**
- [ ] Bài toán bin-packing và vì sao dùng heuristic
- [ ] Hai pha: filter (node nào chạy được) và score (node nào tốt nhất)
- [ ] Tài nguyên: request và allocatable, vì sao lập lịch theo request chứ không theo usage
- [ ] Node selector, node affinity, Pod affinity/anti-affinity
- [ ] Taint và toleration
- [ ] Topology spread
- [ ] Preemption: đuổi Pod ưu tiên thấp
- [ ] Binding: ghi quyết định vào API
- [ ] Optimistic concurrency: scheduler giả định trước (assume), sửa nếu bind thất bại
- [ ] Scheduling framework và plugin
- [ ] Kiến trúc scheduler: tập trung (Borg), chia đôi (Mesos), chia sẻ trạng thái (Omega)

**Đọc:** bài báo *Large-scale cluster management at Google with Borg*, *Omega: flexible, scalable schedulers*

**Lab**
1. Viết scheduler riêng: watch Pod có `schedulerName: my-scheduler` chưa có node, chọn node có nhiều CPU trống nhất, tạo Binding.
2. Thêm filter theo taint và score theo số Pod đang chạy.
3. Tạo 100 Pod và vẽ phân bố Pod trên các node.

**Liên hệ Kubernetes:** kube-scheduler. Pod `Pending` là Pod chưa qua được bước filter.

---

## 11. Agent trên node (kiểu kubelet)

**Mục tiêu:** biến object trong API thành process chạy thật trên máy. Đây là chỗ nối với lộ trình Linux.

**Kiến thức**
- [ ] Agent watch các Pod được gán cho node của mình
- [ ] Vòng đời Pod: Pending, Running, Succeeded, Failed, Unknown
- [ ] CRI: `RunPodSandbox`, `CreateContainer`, `StartContainer`, `StopPodSandbox`
- [ ] Pod sandbox và container `pause` giữ namespace chung
- [ ] Gọi CNI để cấp mạng cho sandbox
- [ ] Mount volume, Secret, ConfigMap vào container
- [ ] Probe: liveness, readiness, startup
- [ ] Restart policy và backoff (CrashLoopBackOff)
- [ ] PLEG: phát hiện thay đổi trạng thái container
- [ ] Báo cáo trạng thái Pod và Node
- [ ] Node heartbeat bằng Lease
- [ ] Eviction khi node thiếu RAM hoặc đĩa
- [ ] Static Pod
- [ ] Dừng Pod: SIGTERM → grace period → SIGKILL (lộ trình Linux mục 3)
- [ ] cgroup cho Pod và QoS class (lộ trình Linux mục 10)

**Lệnh:** `crictl pods`, `crictl ps`, `crictl inspect`, `journalctl -u kubelet`

**Lab**
1. Dùng `crictl` tạo sandbox và container bằng tay với file JSON.
2. Viết agent nhỏ: watch Pod của node mình trong API server từ mục 7, chạy container qua containerd (hoặc runtime mini của lộ trình Linux mục 18), cập nhật `status`.
3. Thêm liveness probe HTTP, restart container khi probe thất bại.
4. Gửi heartbeat bằng Lease. Kill agent và để controller ở control plane đánh dấu node `NotReady`.

**Liên hệ Kubernetes:** kubelet. Runtime mà kubelet gọi chính là thứ bạn đã tự viết ở lộ trình Linux.

---

## 12. Service discovery và mạng cluster

**Mục tiêu:** để workload tìm và gọi được nhau dù Pod liên tục bị tạo lại với IP mới.

**Kiến thức**
- [ ] Mô hình mạng: mọi Pod có IP riêng và gọi được nhau không cần NAT
- [ ] Chia dải IP cho từng node (IPAM theo node, `podCIDR`)
- [ ] Service: IP ảo ổn định trước một nhóm Pod
- [ ] Endpoints và EndpointSlice: danh sách IP Pod đang sẵn sàng
- [ ] Cách kube-proxy biến Service thành rule nftables/iptables hoặc IPVS (lộ trình Linux mục 13)
- [ ] Các loại Service: ClusterIP, NodePort, LoadBalancer, headless
- [ ] DNS nội bộ: `<service>.<namespace>.svc.cluster.local`
- [ ] Readiness quyết định Pod có nằm trong Endpoints hay không
- [ ] Ingress và Gateway API
- [ ] NetworkPolicy
- [ ] Service mesh ở mức ý tưởng (sidecar, mTLS giữa service)

**Lab**
1. Viết controller endpoints: watch Pod theo selector của Service, ghi danh sách IP vào object Endpoints.
2. Viết "proxy" trên mỗi node: watch Service + Endpoints, sinh rule nftables DNAT (nối tiếp lab 4 của lộ trình Linux mục 13).
3. Viết DNS server nhỏ trả lời tên Service từ dữ liệu trong API.

**Liên hệ Kubernetes:** kube-proxy, CoreDNS, EndpointSlice controller, CNI plugin.

---

## 13. Bảo mật: PKI, xác thực, phân quyền

**Mục tiêu:** chỉ đúng người, đúng thành phần mới làm được đúng việc.

**Kiến thức**
- [ ] PKI: CA, certificate, private key, chuỗi tin cậy
- [ ] Tạo CA và ký certificate (`openssl`, `cfssl`)
- [ ] mTLS giữa mọi thành phần
- [ ] Xoay vòng certificate
- [ ] Bootstrap node mới: token, CSR, phê duyệt
- [ ] Xác thực (authn): x509, bearer token, ServiceAccount token (JWT), OIDC
- [ ] Phân quyền (authz): RBAC (Role, ClusterRole, Binding), Node authorizer
- [ ] Admission: validating và mutating webhook
- [ ] Mã hóa Secret khi lưu trong etcd
- [ ] Nguyên tắc quyền tối thiểu
- [ ] Audit log

**Lệnh:** `openssl x509 -text -noout`, `kubectl auth can-i`, `kubectl create token`

**Lab**
1. Tạo CA riêng, ký cert cho server và client, bật mTLS cho API server ở mục 7.
2. Thêm RBAC tối giản: user nào được làm verb nào trên resource nào.
3. Viết validating admission webhook từ chối Pod chạy privileged.

**Liên hệ Kubernetes:** `/etc/kubernetes/pki`, kubeconfig, ServiceAccount, RBAC, Pod Security Admission.

---

## 14. Quan sát: log, metric, trace, event

**Mục tiêu:** biết hệ thống đang làm gì và vì sao nó hỏng.

**Kiến thức**
- [ ] Log có cấu trúc (`log/slog`), mức log
- [ ] Metric: counter, gauge, histogram
- [ ] Prometheus: mô hình pull, label, PromQL cơ bản
- [ ] Cardinality: vì sao không đưa ID vào label
- [ ] Tracing phân tán: span, trace context truyền qua RPC (OpenTelemetry)
- [ ] Health endpoint: `/healthz`, `/readyz`, `/livez`
- [ ] Event của Kubernetes
- [ ] Phương pháp RED và USE
- [ ] SLI, SLO, error budget

**Công cụ:** Prometheus, Grafana, OpenTelemetry, Jaeger

**Lab**
1. Thêm metric Prometheus cho controller ở mục 9: độ dài workqueue, thời gian reconcile, số lỗi.
2. Thêm tracing xuyên qua API server → controller → agent.

**Liên hệ Kubernetes:** mọi thành phần đều có `/metrics`. `kubectl get events`, metrics-server.

---

## 15. Kiểm thử hệ phân tán

**Mục tiêu:** tìm lỗi chỉ xuất hiện khi có máy chết, mạng chậm hoặc thứ tự sự kiện bất thường.

**Kiến thức**
- [ ] Unit test với fake client
- [ ] Integration test với API server và etcd thật (`envtest`)
- [ ] End-to-end test trên cluster tạm (kind)
- [ ] Fault injection: kill process, chậm mạng, mất gói (`tc netem`)
- [ ] Chia cắt mạng giả lập bằng nftables giữa các node
- [ ] Kiểm tra linearizability (Porcupine, Jepsen)
- [ ] Mô phỏng tất định (deterministic simulation)
- [ ] Chaos engineering
- [ ] Property-based test, fuzzing (`go test -fuzz`)
- [ ] Mô hình hóa hình thức ở mức ý tưởng (TLA+)

**Lab**
1. Chạy bộ test Raft ở mục 5 hàng trăm lần liên tiếp để bắt lỗi hiếm.
2. Ghi lại lịch sử thao tác lên KV store và kiểm tra bằng Porcupine.
3. Dùng `tc netem` thêm 200ms trễ và 10% mất gói giữa các node etcd, quan sát hành vi.

**Liên hệ Kubernetes:** Kubernetes có e2e test và conformance test. etcd được kiểm thử bằng Jepsen và robustness test.

---

## 16. Vận hành: nâng cấp, sao lưu, tương thích

**Mục tiêu:** để hệ thống sống được nhiều năm, qua nhiều phiên bản.

**Kiến thức**
- [ ] Rolling update: `maxSurge`, `maxUnavailable`
- [ ] Tương thích ngược giữa các phiên bản thành phần (version skew)
- [ ] Thứ tự nâng cấp: etcd → API server → controller, scheduler → agent
- [ ] Di chuyển dữ liệu khi đổi phiên bản API (storage migration)
- [ ] Sao lưu và khôi phục etcd, thử khôi phục định kỳ
- [ ] Rút node an toàn (drain, cordon), PodDisruptionBudget
- [ ] Lập kế hoạch dung lượng
- [ ] Giới hạn và quota cho từng namespace
- [ ] Runbook và postmortem không đổ lỗi

**Lệnh:** `kubectl drain`, `kubectl cordon`, `kubeadm upgrade plan`, `etcdctl snapshot save`

**Lab**
1. Dựng cluster bằng `kubeadm`, nâng cấp lên một minor version mới.
2. Sao lưu etcd, phá cluster, khôi phục lại từ bản sao lưu.

**Liên hệ Kubernetes:** chính sách version skew, `kubeadm`, PodDisruptionBudget.

---

## 17. Bài tổng kết: tự viết orchestrator mini

Khi xong các mục 5–12, hãy viết một hệ thống (khoảng 3.000–6.000 dòng Go) gồm:

**Control plane**
- [ ] Kho trạng thái: etcd (hoặc KV store trên Raft tự viết ở mục 5)
- [ ] API server: CRUD cho `Node`, `Pod`, `Service`, `ReplicaSet` có `spec`/`status`, `resourceVersion`, watch
- [ ] Xác thực bằng mTLS
- [ ] Controller ReplicaSet: giữ đúng số Pod
- [ ] Controller node lifecycle: đánh dấu node chết khi Lease hết hạn, chuyển Pod sang node khác
- [ ] Scheduler: filter theo tài nguyên, score theo độ trống
- [ ] Leader election cho controller và scheduler

**Data plane (mỗi node)**
- [ ] Agent: watch Pod của node mình, chạy container bằng runtime mini của lộ trình Linux hoặc containerd
- [ ] Cấp IP cho Pod theo `podCIDR` của node, nối mạng giữa các node bằng route hoặc VXLAN
- [ ] Proxy: biến Service thành rule nftables DNAT
- [ ] Gửi heartbeat và báo cáo trạng thái

**CLI**
- [ ] `kaictl apply -f`, `get`, `delete`, `logs`

**Kiểm thử chấp nhận**
- [ ] Tạo ReplicaSet 3 bản sao trên cluster 3 node, Pod gọi được nhau qua IP Service
- [ ] Kill một node, Pod được tạo lại ở node khác trong vòng 1 phút
- [ ] Kill leader của control plane, hệ thống vẫn hoạt động
- [ ] So sánh hành vi với Kubernetes thật trên cùng kịch bản

---

## Tài liệu tham khảo chuẩn

- Sách *Designing Data-Intensive Applications* (Martin Kleppmann): tài liệu nền tảng nhất về hệ phân tán và lưu trữ
- Khóa **MIT 6.5840 Distributed Systems**: https://pdos.csail.mit.edu/6.824 (lab Raft và KV store)
- **Raft**: https://raft.github.io và bài báo *In Search of an Understandable Consensus Algorithm*
- **etcd docs**: https://etcd.io/docs
- **Kubernetes docs, phần Concepts và Reference API**: https://kubernetes.io/docs
- **Kubernetes design proposals / KEP**: https://github.com/kubernetes/enhancements
- **client-go** và **sample-controller**: https://github.com/kubernetes/sample-controller
- **Kubebuilder Book**: https://book.kubebuilder.io
- Bài báo **Borg**, **Omega**, *Borg, Omega, and Kubernetes* (ACM Queue)
- Sách *Programming Kubernetes* (Hausenblas, Schimanski): controller, informer, CRD
- **Kubernetes the Hard Way**: https://github.com/kelseyhightower/kubernetes-the-hard-way
- **Jepsen**: https://jepsen.io (phân tích lỗi của các hệ phân tán thật)
