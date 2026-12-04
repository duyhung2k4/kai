// Command kailet is the kai node agent. It talks to the container runtime
// (containerd) over CRI. Must run as root to access the runtime socket.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	runtimeapi "k8s.io/cri-api/pkg/apis/runtime/v1"
)

const logRoot = "/var/log/kai/pods"

func main() {
	endpoint := flag.String("endpoint", "unix:///run/containerd/containerd.sock", "địa chỉ CRI của runtime")
	flag.Usage = usage
	flag.Parse()
	if flag.NArg() == 0 {
		usage()
		os.Exit(2)
	}

	c, err := dial(*endpoint)
	if err != nil {
		fail(err)
	}
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	cmd, args := flag.Arg(0), flag.Args()[1:]
	switch cmd {
	case "version":
		err = cmdVersion(ctx, c)
	case "images":
		err = cmdImages(ctx, c)
	case "pull":
		err = cmdPull(ctx, c, args)
	case "run":
		err = cmdRun(ctx, c, args)
	case "pods":
		err = cmdPods(ctx, c, args)
	case "ps":
		err = cmdPs(ctx, c, args)
	case "inspect":
		err = cmdInspect(ctx, c, args)
	case "exec":
		err = cmdExec(ctx, c, args)
	case "logs":
		err = cmdLogs(args)
	case "rm":
		err = cmdRm(ctx, c, args)
	default:
		err = fmt.Errorf("lệnh không hợp lệ: %q", cmd)
	}
	if err != nil {
		fail(err)
	}
}

func cmdVersion(ctx context.Context, c *criClient) error {
	v, err := c.rt.Version(ctx, &runtimeapi.VersionRequest{})
	if err != nil {
		return err
	}
	fmt.Printf("Runtime:     %s %s\n", v.RuntimeName, v.RuntimeVersion)
	fmt.Printf("CRI version: %s\n", v.RuntimeApiVersion)

	st, err := c.rt.Status(ctx, &runtimeapi.StatusRequest{})
	if err != nil {
		return err
	}
	fmt.Println("Conditions:")
	for _, cond := range st.Status.Conditions {
		fmt.Printf("  %-36s %-5v %s\n", cond.Type, cond.Status, cond.Reason)
	}
	return nil
}

func cmdImages(ctx context.Context, c *criClient) error {
	resp, err := c.img.ListImages(ctx, &runtimeapi.ListImagesRequest{})
	if err != nil {
		return err
	}
	w := table("IMAGE", "ID", "SIZE")
	for _, im := range resp.Images {
		name := "<none>"
		if len(im.RepoTags) > 0 {
			name = im.RepoTags[0]
		} else if len(im.RepoDigests) > 0 {
			name = im.RepoDigests[0]
		}
		fmt.Fprintf(w, "%s\t%s\t%s\n", name, short(im.Id), humanSize(im.GetSize()))
	}
	return w.Flush()
}

func cmdPull(ctx context.Context, c *criClient, args []string) error {
	if len(args) != 1 {
		return errors.New("cách dùng: pull <image>")
	}
	ref, err := pull(ctx, c, args[0])
	if err != nil {
		return err
	}
	fmt.Printf("Pulled %s\n  -> %s\n", args[0], ref)
	return nil
}

func pull(ctx context.Context, c *criClient, image string) (string, error) {
	resp, err := c.img.PullImage(ctx, &runtimeapi.PullImageRequest{
		Image: &runtimeapi.ImageSpec{Image: image},
	})
	if err != nil {
		return "", err
	}
	return resp.ImageRef, nil
}

func cmdRun(ctx context.Context, c *criClient, args []string) error {
	if len(args) < 2 {
		return errors.New("cách dùng: run <pod> <image> [cmd...]")
	}
	name, image, command := args[0], args[1], args[2:]

	if existing, err := c.findPod(ctx, name); err != nil {
		return err
	} else if existing != nil {
		return fmt.Errorf("pod %q đã tồn tại (sandbox %s), xóa trước bằng: rm %s", name, short(existing.Id), name)
	}

	fmt.Printf("[1/4] PullImage %s\n", image)
	if _, err := pull(ctx, c, image); err != nil {
		return err
	}

	logDir := filepath.Join(logRoot, name)
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return err
	}
	labels := map[string]string{labelManaged: "true", labelPod: name}

	// The zero value of NamespaceMode is POD, so every field must be set
	// explicitly, and the same options must be passed to both the sandbox
	// and the container config.
	nsOpts := &runtimeapi.NamespaceOption{
		// Host network until a CNI config exists (NetworkReady=false).
		// This also shares the host UTS namespace, so Hostname cannot be set.
		Network: runtimeapi.NamespaceMode_NODE,
		// Per-container PID namespace, matching kubelet's default.
		Pid: runtimeapi.NamespaceMode_CONTAINER,
		Ipc: runtimeapi.NamespaceMode_POD,
	}

	sandboxCfg := &runtimeapi.PodSandboxConfig{
		Metadata: &runtimeapi.PodSandboxMetadata{
			Name:      name,
			Namespace: "kai",
			Uid:       fmt.Sprintf("%s-%d", name, time.Now().UnixNano()),
		},
		LogDirectory: logDir,
		Labels:       labels,
		Linux: &runtimeapi.LinuxPodSandboxConfig{
			// containerd uses SystemdCgroup=true, so the parent must be a systemd slice.
			CgroupParent:    "kai.slice",
			SecurityContext: &runtimeapi.LinuxSandboxSecurityContext{NamespaceOptions: nsOpts},
		},
	}
	fmt.Println("[2/4] RunPodSandbox")
	sb, err := c.rt.RunPodSandbox(ctx, &runtimeapi.RunPodSandboxRequest{Config: sandboxCfg})
	if err != nil {
		return err
	}

	fmt.Println("[3/4] CreateContainer")
	ctr, err := c.rt.CreateContainer(ctx, &runtimeapi.CreateContainerRequest{
		PodSandboxId:  sb.PodSandboxId,
		SandboxConfig: sandboxCfg,
		Config: &runtimeapi.ContainerConfig{
			Metadata: &runtimeapi.ContainerMetadata{Name: "app"},
			Image:    &runtimeapi.ImageSpec{Image: image},
			Command:  command, // empty: use the image's Entrypoint/Cmd
			Labels:   labels,
			LogPath:  "app.log", // relative to the sandbox LogDirectory
			Linux: &runtimeapi.LinuxContainerConfig{
				SecurityContext: &runtimeapi.LinuxContainerSecurityContext{NamespaceOptions: nsOpts},
			},
		},
	})
	if err != nil {
		return err
	}

	fmt.Println("[4/4] StartContainer")
	if _, err := c.rt.StartContainer(ctx, &runtimeapi.StartContainerRequest{ContainerId: ctr.ContainerId}); err != nil {
		return err
	}

	fmt.Printf("\nPod %q đang chạy\n  sandbox:   %s\n  container: %s\n  log:       %s\n",
		name, short(sb.PodSandboxId), short(ctr.ContainerId), filepath.Join(logDir, "app.log"))
	return nil
}

func cmdPods(ctx context.Context, c *criClient, args []string) error {
	all := hasFlag(args, "-all")
	req := &runtimeapi.ListPodSandboxRequest{}
	if !all {
		req.Filter = &runtimeapi.PodSandboxFilter{LabelSelector: map[string]string{labelManaged: "true"}}
	}
	resp, err := c.rt.ListPodSandbox(ctx, req)
	if err != nil {
		return err
	}
	w := table("POD", "NAMESPACE", "STATE", "SANDBOX ID", "CREATED")
	for _, p := range resp.Items {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", p.Metadata.Name, p.Metadata.Namespace,
			strings.TrimPrefix(p.State.String(), "SANDBOX_"), short(p.Id), age(p.CreatedAt))
	}
	return w.Flush()
}

func cmdPs(ctx context.Context, c *criClient, args []string) error {
	all := hasFlag(args, "-all")
	req := &runtimeapi.ListContainersRequest{}
	if !all {
		req.Filter = &runtimeapi.ContainerFilter{LabelSelector: map[string]string{labelManaged: "true"}}
	}
	resp, err := c.rt.ListContainers(ctx, req)
	if err != nil {
		return err
	}
	w := table("POD", "CONTAINER", "STATE", "IMAGE", "CONTAINER ID", "CREATED")
	for _, ct := range resp.Containers {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", ct.Labels[labelPod], ct.Metadata.Name,
			strings.TrimPrefix(ct.State.String(), "CONTAINER_"), ct.Image.Image, short(ct.Id), age(ct.CreatedAt))
	}
	return w.Flush()
}

func cmdInspect(ctx context.Context, c *criClient, args []string) error {
	if len(args) != 1 {
		return errors.New("cách dùng: inspect <pod>")
	}
	p, err := mustFindPod(ctx, c, args[0])
	if err != nil {
		return err
	}
	ps, err := c.rt.PodSandboxStatus(ctx, &runtimeapi.PodSandboxStatusRequest{PodSandboxId: p.Id})
	if err != nil {
		return err
	}
	s := ps.Status
	fmt.Printf("Pod %s\n  sandbox id: %s\n  state:      %s\n  network:    %s\n",
		s.Metadata.Name, s.Id, s.State, s.Linux.GetNamespaces().GetOptions().GetNetwork())
	if ip := s.Network.GetIp(); ip != "" {
		fmt.Printf("  pod IP:     %s\n", ip)
	}

	ctrs, err := c.containersOf(ctx, p.Id)
	if err != nil {
		return err
	}
	for _, ct := range ctrs {
		cs, err := c.rt.ContainerStatus(ctx, &runtimeapi.ContainerStatusRequest{ContainerId: ct.Id})
		if err != nil {
			return err
		}
		st := cs.Status
		fmt.Printf("\nContainer %s\n  id:        %s\n  image:     %s\n  image ref: %s\n  state:     %s\n",
			st.Metadata.Name, st.Id, st.Image.Image, st.ImageRef, st.State)
		if st.StartedAt > 0 {
			fmt.Printf("  started:   %s\n", time.Unix(0, st.StartedAt).Format(time.RFC3339))
		}
		if st.State == runtimeapi.ContainerState_CONTAINER_EXITED {
			fmt.Printf("  exit code: %d (%s)\n", st.ExitCode, st.Reason)
		}
		fmt.Printf("  log:       %s\n", st.LogPath)
	}
	return nil
}

func cmdExec(ctx context.Context, c *criClient, args []string) error {
	if len(args) < 2 {
		return errors.New("cách dùng: exec <pod> <cmd...>")
	}
	ct, err := appContainer(ctx, c, args[0])
	if err != nil {
		return err
	}
	resp, err := c.rt.ExecSync(ctx, &runtimeapi.ExecSyncRequest{
		ContainerId: ct.Id,
		Cmd:         args[1:],
		Timeout:     10, // seconds
	})
	if err != nil {
		return err
	}
	os.Stdout.Write(resp.Stdout)
	os.Stderr.Write(resp.Stderr)
	if resp.ExitCode != 0 {
		return fmt.Errorf("lệnh thoát với code %d", resp.ExitCode)
	}
	return nil
}

// cmdLogs prints a container log written in the CRI log format:
//
//	<RFC3339Nano timestamp> <stdout|stderr> <F|P> <message>
//
// F marks a full line, P a partial line that continues in the next entry.
func cmdLogs(args []string) error {
	if len(args) != 1 {
		return errors.New("cách dùng: logs <pod>")
	}
	data, err := os.ReadFile(filepath.Join(logRoot, args[0], "app.log"))
	if err != nil {
		return err
	}
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		parts := strings.SplitN(line, " ", 4)
		if len(parts) != 4 {
			continue
		}
		if parts[2] == "P" {
			fmt.Print(parts[3])
		} else {
			fmt.Println(parts[3])
		}
	}
	return nil
}

func cmdRm(ctx context.Context, c *criClient, args []string) error {
	if len(args) != 1 {
		return errors.New("cách dùng: rm <pod>")
	}
	p, err := mustFindPod(ctx, c, args[0])
	if err != nil {
		return err
	}
	ctrs, err := c.containersOf(ctx, p.Id)
	if err != nil {
		return err
	}
	for _, ct := range ctrs {
		// SIGTERM first, SIGKILL after Timeout seconds.
		if _, err := c.rt.StopContainer(ctx, &runtimeapi.StopContainerRequest{ContainerId: ct.Id, Timeout: 5}); err != nil {
			return err
		}
		if _, err := c.rt.RemoveContainer(ctx, &runtimeapi.RemoveContainerRequest{ContainerId: ct.Id}); err != nil {
			return err
		}
		fmt.Printf("Removed container %s (%s)\n", ct.Metadata.Name, short(ct.Id))
	}
	// Tear down containers first, then the sandbox that holds their namespaces.
	if _, err := c.rt.StopPodSandbox(ctx, &runtimeapi.StopPodSandboxRequest{PodSandboxId: p.Id}); err != nil {
		return err
	}
	if _, err := c.rt.RemovePodSandbox(ctx, &runtimeapi.RemovePodSandboxRequest{PodSandboxId: p.Id}); err != nil {
		return err
	}
	fmt.Printf("Removed pod %s (%s)\n", p.Metadata.Name, short(p.Id))
	return nil
}

func mustFindPod(ctx context.Context, c *criClient, name string) (*runtimeapi.PodSandbox, error) {
	p, err := c.findPod(ctx, name)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, fmt.Errorf("không tìm thấy pod %q", name)
	}
	return p, nil
}

func appContainer(ctx context.Context, c *criClient, pod string) (*runtimeapi.Container, error) {
	p, err := mustFindPod(ctx, c, pod)
	if err != nil {
		return nil, err
	}
	ctrs, err := c.containersOf(ctx, p.Id)
	if err != nil {
		return nil, err
	}
	if len(ctrs) == 0 {
		return nil, fmt.Errorf("pod %q không có container", pod)
	}
	return ctrs[0], nil
}

func table(headers ...string) *tabwriter.Writer {
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, strings.Join(headers, "\t"))
	return w
}

func short(id string) string {
	id = strings.TrimPrefix(id, "sha256:")
	if len(id) > 13 {
		return id[:13]
	}
	return id
}

func age(createdAtNano int64) string {
	return time.Since(time.Unix(0, createdAtNano)).Round(time.Second).String() + " ago"
}

func humanSize(b uint64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1fGB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1fMB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1fKB", float64(b)/(1<<10))
	}
	return fmt.Sprintf("%dB", b)
}

func hasFlag(args []string, f string) bool {
	for _, a := range args {
		if a == f {
			return true
		}
	}
	return false
}

func usage() {
	fmt.Fprint(os.Stderr, `kailet: gọi trực tiếp các hàm CRI (cần quyền root)

Cách dùng: kailet [-endpoint unix:///run/containerd/containerd.sock] <lệnh> [tham số]

  version                      Version, Status
  images                       ListImages
  pull <image>                 PullImage
  run <pod> <image> [cmd...]   PullImage, RunPodSandbox, CreateContainer, StartContainer
  pods [-all]                  ListPodSandbox
  ps   [-all]                  ListContainers
  inspect <pod>                PodSandboxStatus, ContainerStatus
  exec <pod> <cmd...>          ExecSync
  logs <pod>                   đọc file log của container
  rm <pod>                     StopContainer, RemoveContainer, StopPodSandbox, RemovePodSandbox
`)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "lỗi:", err)
	os.Exit(1)
}
