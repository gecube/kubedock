package restore

import (
	"context"
	"encoding/json"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/joyrex2001/kubedock/internal/backend"
	"github.com/joyrex2001/kubedock/internal/config"
	"github.com/joyrex2001/kubedock/internal/model"
	"github.com/joyrex2001/kubedock/internal/model/types"
)

// fakeBackend answers the status of a container from a map; the other
// methods are not called by Restore.
type fakeBackend struct {
	backend.Backend
	states  map[string]backend.DeployState
	codes   map[string]int
	proxied []string
}

func (f *fakeBackend) GetContainerStatus(tainr *types.Container) (backend.DeployState, error) {
	tainr.ExitCode = f.codes[tainr.ShortID]
	return f.states[tainr.ShortID], nil
}

func (f *fakeBackend) GetPodIP(tainr *types.Container) (string, error) { return "10.0.0.7", nil }

func (f *fakeBackend) CreateReverseProxies(tainr *types.Container) {
	f.proxied = append(f.proxied, tainr.ShortID)
}

func (f *fakeBackend) CreatePortForwards(tainr *types.Container) {}

func pod(tainr *types.Container) *corev1.Pod {
	return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name: tainr.GetPodName(), Namespace: "kd",
		Labels: map[string]string{config.LabelContainerID: tainr.ShortID},
	}}
}

func TestStoreWritesAndDeletesRecords(t *testing.T) {
	db, err := model.New()
	if err != nil {
		t.Fatal(err)
	}
	cli := fake.NewSimpleClientset()
	st := NewStore(cli, "kd", "ci", db)

	tainr := &types.Container{ID: "a1a1a1a1a1a1ffff", ShortID: "a1a1a1a1a1a1", Name: "db", Image: "postgres", Env: []string{"PASSWORD=x"}, Running: true, MappedPorts: map[int]int{5432: 30123}}
	if err := st.SaveContainer(tainr); err != nil {
		t.Fatal(err)
	}
	tainr.Name = "renamed"
	if err := st.SaveContainer(tainr); err != nil {
		t.Fatal(err)
	}
	secret, err := cli.CoreV1().Secrets("kd").Get(context.Background(), "kubedock-ci-a1a1a1a1a1a1", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("expected a record, but got %s", err)
	}
	if secret.Labels[LabelRecord] != "container" || secret.Labels[LabelRecordInstance] != "ci" {
		t.Errorf("unexpected labels %v", secret.Labels)
	}
	if _, ok := secret.Labels[config.LabelContainerID]; ok {
		t.Errorf("a record must not carry the container id label, or deleting the pod's resources deletes it: %v", secret.Labels)
	}
	rec := containerRecord{}
	if err := json.Unmarshal(secret.Data[recordKey], &rec); err != nil {
		t.Fatal(err)
	}
	if rec.Version != recordVersion || rec.Name != "renamed" || !rec.Running || rec.Env[0] != "PASSWORD=x" || rec.MappedPorts[5432] != 30123 {
		t.Errorf("unexpected record %+v", rec)
	}

	if err := st.DeleteContainer(tainr); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteContainer(tainr); err != nil {
		t.Errorf("deleting a missing record should succeed, but got %s", err)
	}
	secrets, _ := cli.CoreV1().Secrets("kd").List(context.Background(), metav1.ListOptions{})
	if len(secrets.Items) != 0 {
		t.Errorf("expected no records, but got %d", len(secrets.Items))
	}
}

func TestStoreDropsLargePreArchives(t *testing.T) {
	db, _ := model.New()
	cli := fake.NewSimpleClientset()
	st := NewStore(cli, "kd", "ci", db)
	tainr := &types.Container{ID: "b2b2b2b2b2b2ffff", ShortID: "b2b2b2b2b2b2", PreArchives: []types.PreArchive{{Path: "/x", Archive: make([]byte, maxRecordSize)}}}
	if err := st.SaveContainer(tainr); err != nil {
		t.Fatal(err)
	}
	secret, _ := cli.CoreV1().Secrets("kd").Get(context.Background(), "kubedock-ci-b2b2b2b2b2b2", metav1.GetOptions{})
	rec := containerRecord{}
	_ = json.Unmarshal(secret.Data[recordKey], &rec)
	if len(rec.PreArchives) != 0 || rec.ID != tainr.ID {
		t.Errorf("expected the record without the pre-archives, but got %d of them", len(rec.PreArchives))
	}
}

func TestRestore(t *testing.T) {
	db, err := model.New()
	if err != nil {
		t.Fatal(err)
	}
	running := &types.Container{ID: "c3c3c3c3c3c3ffff", ShortID: "c3c3c3c3c3c3", Name: "running", Running: true, ExposedPorts: map[string]interface{}{"80/tcp": struct{}{}}, MappedPorts: map[int]int{40080: 80}}
	exited := &types.Container{ID: "d4d4d4d4d4d4ffff", ShortID: "d4d4d4d4d4d4", Name: "exited", Running: true}
	gone := &types.Container{ID: "e5e5e5e5e5e5ffff", ShortID: "e5e5e5e5e5e5", Name: "gone", Running: true}
	created := &types.Container{ID: "f6f6f6f6f6f6ffff", ShortID: "f6f6f6f6f6f6", Name: "created"}
	foreign := &types.Container{ID: "a7a7a7a7a7a7ffff", ShortID: "a7a7a7a7a7a7", Name: "foreign", Running: true}

	fpod := pod(foreign)
	fpod.Labels[config.LabelContainerID] = "somethingelse"
	cli := fake.NewSimpleClientset(pod(running), pod(exited), fpod)
	st := NewStore(cli, "kd", "ci", db)
	for _, tainr := range []*types.Container{running, exited, gone, created, foreign} {
		if err := st.SaveContainer(tainr); err != nil {
			t.Fatal(err)
		}
	}
	// a record of another instance is not restored
	other := NewStore(cli, "kd", "other", db)
	if err := other.SaveContainer(&types.Container{ID: "b8b8b8b8b8b8ffff", ShortID: "b8b8b8b8b8b8", Name: "other"}); err != nil {
		t.Fatal(err)
	}
	netw := &types.Network{ID: "n1n1n1n1n1n1ffff", ShortID: "n1n1n1n1n1n1", Name: "net1"}
	vol := &types.Volume{Name: "vol1"}
	img := &types.Image{ID: "i1i1i1i1i1i1ffff", ShortID: "i1i1i1i1i1i1", Name: "alpine:3.20"}
	if err := db.SaveNetwork(netw); err != nil {
		t.Fatal(err)
	}
	_ = db.SaveVolume(vol)
	_ = db.SaveImage(img)
	if err := st.StateChanged(); err != nil {
		t.Fatal(err)
	}
	_ = db.DeleteNetwork(netw)
	_ = db.DeleteVolume(vol)
	_ = db.DeleteImage(img)

	kub := &fakeBackend{
		states: map[string]backend.DeployState{"c3c3c3c3c3c3": backend.DeployRunning, "d4d4d4d4d4d4": backend.DeployCompleted},
		codes:  map[string]int{"d4d4d4d4d4d4": 3},
	}
	if err := st.Restore(kub, Options{ReverseProxy: true}); err != nil {
		t.Fatal(err)
	}

	get := func(id string) *types.Container {
		tainr, err := db.GetContainer(id)
		if err != nil {
			t.Fatalf("container %s not restored: %s", id, err)
		}
		return tainr
	}
	if c := get("c3c3c3c3c3c3"); !c.Running || c.Completed || c.HostIP != "10.0.0.7" {
		t.Errorf("expected running with the pod IP, but got running=%t completed=%t ip=%s", c.Running, c.Completed, c.HostIP)
	}
	if len(kub.proxied) != 1 || kub.proxied[0] != "c3c3c3c3c3c3" {
		t.Errorf("expected the reverse proxy of the running container to be opened, but got %v", kub.proxied)
	}
	if c := get("d4d4d4d4d4d4"); c.Running || !c.Completed || c.ExitCode != 3 {
		t.Errorf("expected exited with 3, but got running=%t completed=%t code=%d", c.Running, c.Completed, c.ExitCode)
	}
	for _, id := range []string{"e5e5e5e5e5e5", "a7a7a7a7a7a7"} {
		if c := get(id); c.Running || !c.Completed || c.ExitCode != 137 {
			t.Errorf("%s: expected exited with 137 for a pod that is gone, but got running=%t completed=%t code=%d", id, c.Running, c.Completed, c.ExitCode)
		}
	}
	if c := get("f6f6f6f6f6f6"); c.Running || c.Completed {
		t.Errorf("expected a created container to stay created, but got running=%t completed=%t", c.Running, c.Completed)
	}
	if _, err := db.GetContainer("b8b8b8b8b8b8"); err == nil {
		t.Errorf("restored a container of another instance")
	}
	if _, err := db.GetNetworkByName("net1"); err != nil {
		t.Errorf("network not restored: %s", err)
	}
	if _, err := db.GetVolume("vol1"); err != nil {
		t.Errorf("volume not restored: %s", err)
	}
	if _, err := db.GetImageByName("alpine:3.20"); err != nil {
		t.Errorf("image not restored: %s", err)
	}

	// once the store is set, the database keeps the records up to date
	db.SetStore(st)
	defer db.SetStore(nil)
	c := get("f6f6f6f6f6f6")
	if err := db.DeleteContainer(c); err != nil {
		t.Fatal(err)
	}
	if _, err := cli.CoreV1().Secrets("kd").Get(context.Background(), "kubedock-ci-f6f6f6f6f6f6", metav1.GetOptions{}); err == nil {
		t.Errorf("record of a removed container is still there")
	}

	if err := st.DeleteAll(); err != nil {
		t.Fatal(err)
	}
	secrets, _ := cli.CoreV1().Secrets("kd").List(context.Background(), metav1.ListOptions{})
	if len(secrets.Items) != 1 || secrets.Items[0].Labels[LabelRecordInstance] != "other" {
		t.Errorf("expected only the record of the other instance to be left, but got %d", len(secrets.Items))
	}
}
