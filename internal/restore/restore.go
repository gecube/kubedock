package restore

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/klog"

	"github.com/joyrex2001/kubedock/internal/backend"
	"github.com/joyrex2001/kubedock/internal/config"
	"github.com/joyrex2001/kubedock/internal/model/types"
)

// Options configures Restore.
type Options struct {
	// ReverseProxy opens the reverse proxies of running containers again.
	ReverseProxy bool
	// PortForward opens the port-forwards of running containers again.
	PortForward bool
}

// Restore rebuilds the database from the records of the instance: first
// the networks, volumes and images, then the containers, whose state is
// taken from their pods. A container that was running and whose pod is
// gone is reported as exited (with code 137 if it has none), and never
// started again behind the back of the client. It must run before the
// store is set on the database, as it saves the restored records there.
func (s *Store) Restore(kub backend.Backend, opts Options) error {
	secrets, err := s.cli.CoreV1().Secrets(s.namespace).List(context.Background(), metav1.ListOptions{
		LabelSelector: LabelRecordInstance + "=" + s.instance,
	})
	if err != nil {
		return fmt.Errorf("error listing records: %w", err)
	}
	for _, secret := range secrets.Items {
		if secret.Labels[LabelRecord] != "state" {
			continue
		}
		rec := stateRecord{}
		if err := json.Unmarshal(secret.Data[recordKey], &rec); err != nil {
			return fmt.Errorf("error reading record %s: %w", secret.Name, err)
		}
		if rec.Version > recordVersion {
			return fmt.Errorf("record %s has version %d, newer than %d", secret.Name, rec.Version, recordVersion)
		}
		for _, netw := range rec.Networks {
			if err := s.db.SaveNetwork(netw); err != nil {
				return err
			}
		}
		for _, vol := range rec.Volumes {
			if err := s.db.SaveVolume(vol); err != nil {
				return err
			}
		}
		for _, img := range rec.Images {
			if err := s.db.SaveImage(img); err != nil {
				return err
			}
		}
		klog.Infof("restored %d networks, %d volumes and %d images", len(rec.Networks), len(rec.Volumes), len(rec.Images))
	}
	n := 0
	for _, secret := range secrets.Items {
		if secret.Labels[LabelRecord] != "container" {
			continue
		}
		rec := containerRecord{}
		if err := json.Unmarshal(secret.Data[recordKey], &rec); err != nil {
			return fmt.Errorf("error reading record %s: %w", secret.Name, err)
		}
		if rec.Version > recordVersion {
			return fmt.Errorf("record %s has version %d, newer than %d", secret.Name, rec.Version, recordVersion)
		}
		tainr := fromRecord(rec)
		if err := s.restoreState(kub, tainr, opts); err != nil {
			return err
		}
		if err := s.db.SaveContainer(tainr); err != nil {
			return err
		}
		n++
	}
	klog.Infof("restored %d containers", n)
	return nil
}

// restoreState sets the state of a restored container that was running
// from its pod.
func (s *Store) restoreState(kub backend.Backend, tainr *types.Container, opts Options) error {
	if !tainr.Running {
		return nil
	}
	pod, err := s.cli.CoreV1().Pods(s.namespace).Get(context.Background(), tainr.GetPodName(), metav1.GetOptions{})
	if err != nil && !errors.IsNotFound(err) {
		return fmt.Errorf("error getting the pod of container %s: %w", tainr.ShortID, err)
	}
	if errors.IsNotFound(err) || pod.Labels[config.LabelContainerID] != tainr.ShortID {
		klog.Warningf("pod of container %s is gone, reporting it as exited", tainr.ShortID)
		tainr.Running = false
		tainr.Completed = true
		tainr.Finished = time.Now()
		if tainr.ExitCode == 0 {
			tainr.ExitCode = 137
		}
		return nil
	}
	state, err := kub.GetContainerStatus(tainr)
	if err != nil {
		klog.Warningf("container %s: %s", tainr.ShortID, err)
	}
	switch state {
	case backend.DeployCompleted:
		tainr.Running = false
		tainr.Completed = true
		tainr.Finished = time.Now()
	case backend.DeployFailed:
		tainr.Running = false
		tainr.Failed = true
	default:
		if len(tainr.GetServicePorts()) == 0 {
			break
		}
		if opts.PortForward {
			kub.CreatePortForwards(tainr)
			break
		}
		if ip, err := kub.GetPodIP(tainr); err == nil {
			tainr.HostIP = ip
		}
		if opts.ReverseProxy {
			kub.CreateReverseProxies(tainr)
		}
	}
	return nil
}
