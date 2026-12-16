// Package restore keeps the state of a kubedock instance with a stable id
// (--instance-id) in the cluster, and restores it when kubedock restarts:
// a record per container, and one record with the networks, volumes and
// images of the instance. The records are secrets, as a container's record
// holds its environment.
package restore

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/klog"

	"github.com/joyrex2001/kubedock/internal/model"
	"github.com/joyrex2001/kubedock/internal/model/types"
)

const (
	// LabelRecord is set on the records, to "container" or "state".
	LabelRecord = "kubedock.record"
	// LabelRecordInstance holds the instance id the record belongs to.
	LabelRecordInstance = "kubedock.record-instance"
	// recordKey is the key of the record in the data of its secret.
	recordKey = "record.json"
	// recordVersion is the format version of the records.
	recordVersion = 1
	// maxRecordSize is the largest record that is written with the files
	// that are copied before the start; a larger one is written without
	// them (secrets hold at most 1MiB).
	maxRecordSize = 900 * 1024
)

// containerRecord is what is stored of a container: everything but its
// runtime state (channels, locks).
type containerRecord struct {
	Version        int
	ID             string
	ShortID        string
	Name           string
	Hostname       string
	Image          string
	Labels         map[string]string
	Entrypoint     []string
	Cmd            []string
	Env            []string
	Binds          []string
	Mounts         []types.Mount
	PreArchives    []types.PreArchive
	HostIP         string
	ExposedPorts   map[string]interface{}
	ImagePorts     map[string]interface{}
	HostPorts      map[int]int
	MappedPorts    map[int]int
	Networks       map[string]interface{}
	NetworkAliases []string
	Running        bool
	Completed      bool
	Failed         bool
	Stopped        bool
	Killed         bool
	ExitCode       int
	AutoRemove     bool
	Tty            bool
	OpenStdin      bool
	StdinOnce      bool
	Created        time.Time
	Finished       time.Time
}

// stateRecord holds the networks, volumes and images of the instance.
type stateRecord struct {
	Version  int
	Networks []*types.Network
	Volumes  []*types.Volume
	Images   []*types.Image
}

// Store writes the records of one instance.
type Store struct {
	cli       kubernetes.Interface
	namespace string
	instance  string
	db        *model.Database
	mu        sync.Mutex
}

// NewStore returns a Store for the given instance id.
func NewStore(cli kubernetes.Interface, namespace, instance string, db *model.Database) *Store {
	return &Store{cli: cli, namespace: namespace, instance: instance, db: db}
}

// containerSecret is the name of the record of the container with the
// given short id.
func (s *Store) containerSecret(shortID string) string {
	return fmt.Sprintf("kubedock-%s-%s", s.instance, shortID)
}

// stateSecret is the name of the record of the networks, volumes and images.
func (s *Store) stateSecret() string {
	return fmt.Sprintf("kubedock-%s-state", s.instance)
}

// SaveContainer writes the record of the given container.
func (s *Store) SaveContainer(tainr *types.Container) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := toRecord(tainr)
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if len(data) > maxRecordSize && len(rec.PreArchives) > 0 {
		klog.Warningf("record of container %s is too large, storing it without the files copied before its start", tainr.ShortID)
		rec.PreArchives = nil
		if data, err = json.Marshal(rec); err != nil {
			return err
		}
	}
	return s.write(s.containerSecret(tainr.ShortID), "container", data)
}

// DeleteContainer deletes the record of the given container.
func (s *Store) DeleteContainer(tainr *types.Container) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.cli.CoreV1().Secrets(s.namespace).Delete(context.Background(), s.containerSecret(tainr.ShortID), metav1.DeleteOptions{})
	if errors.IsNotFound(err) {
		return nil
	}
	return err
}

// StateChanged writes the record of the networks, volumes and images.
func (s *Store) StateChanged() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := stateRecord{Version: recordVersion}
	netws, err := s.db.GetNetworks()
	if err != nil {
		return err
	}
	for _, netw := range netws {
		if !netw.IsPredefined() {
			rec.Networks = append(rec.Networks, netw)
		}
	}
	if rec.Volumes, err = s.db.GetVolumes(); err != nil {
		return err
	}
	if rec.Images, err = s.db.GetImages(); err != nil {
		return err
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return s.write(s.stateSecret(), "state", data)
}

// DeleteAll deletes every record of the instance.
func (s *Store) DeleteAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	secrets, err := s.cli.CoreV1().Secrets(s.namespace).List(context.Background(), metav1.ListOptions{
		LabelSelector: LabelRecordInstance + "=" + s.instance,
	})
	if err != nil {
		return err
	}
	for _, secret := range secrets.Items {
		err := s.cli.CoreV1().Secrets(s.namespace).Delete(context.Background(), secret.Name, metav1.DeleteOptions{})
		if err != nil && !errors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

// write creates or replaces the record secret with the given name.
func (s *Store) write(name, kind string, data []byte) error {
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: s.namespace,
			Labels: map[string]string{
				LabelRecord:         kind,
				LabelRecordInstance: s.instance,
			},
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{recordKey: data},
	}
	secrets := s.cli.CoreV1().Secrets(s.namespace)
	_, err := secrets.Update(context.Background(), secret, metav1.UpdateOptions{})
	if errors.IsNotFound(err) {
		_, err = secrets.Create(context.Background(), secret, metav1.CreateOptions{})
		if errors.IsAlreadyExists(err) {
			_, err = secrets.Update(context.Background(), secret, metav1.UpdateOptions{})
		}
	}
	return err
}

// toRecord returns the record of the given container.
func toRecord(tainr *types.Container) containerRecord {
	running, completed, failed, exitCode, finished := tainr.StatusSnapshot()
	return containerRecord{
		Version:        recordVersion,
		ID:             tainr.ID,
		ShortID:        tainr.ShortID,
		Name:           tainr.Name,
		Hostname:       tainr.Hostname,
		Image:          tainr.Image,
		Labels:         tainr.Labels,
		Entrypoint:     tainr.Entrypoint,
		Cmd:            tainr.Cmd,
		Env:            tainr.Env,
		Binds:          tainr.Binds,
		Mounts:         tainr.Mounts,
		PreArchives:    tainr.PreArchives,
		HostIP:         tainr.HostIP,
		ExposedPorts:   tainr.ExposedPorts,
		ImagePorts:     tainr.ImagePorts,
		HostPorts:      tainr.HostPorts,
		MappedPorts:    tainr.MappedPorts,
		Networks:       tainr.Networks,
		NetworkAliases: tainr.NetworkAliases,
		Running:        running,
		Completed:      completed,
		Failed:         failed,
		Stopped:        tainr.Stopped,
		Killed:         tainr.Killed,
		ExitCode:       exitCode,
		AutoRemove:     tainr.AutoRemove,
		Tty:            tainr.Tty,
		OpenStdin:      tainr.OpenStdin,
		StdinOnce:      tainr.StdinOnce,
		Created:        tainr.Created,
		Finished:       finished,
	}
}

// fromRecord returns the container of the given record.
func fromRecord(rec containerRecord) *types.Container {
	return &types.Container{
		ID:             rec.ID,
		ShortID:        rec.ShortID,
		Name:           rec.Name,
		Hostname:       rec.Hostname,
		Image:          rec.Image,
		Labels:         rec.Labels,
		Entrypoint:     rec.Entrypoint,
		Cmd:            rec.Cmd,
		Env:            rec.Env,
		Binds:          rec.Binds,
		Mounts:         rec.Mounts,
		PreArchives:    rec.PreArchives,
		HostIP:         rec.HostIP,
		ExposedPorts:   rec.ExposedPorts,
		ImagePorts:     rec.ImagePorts,
		HostPorts:      rec.HostPorts,
		MappedPorts:    rec.MappedPorts,
		Networks:       rec.Networks,
		NetworkAliases: rec.NetworkAliases,
		Running:        rec.Running,
		Completed:      rec.Completed,
		Failed:         rec.Failed,
		Stopped:        rec.Stopped,
		Killed:         rec.Killed,
		ExitCode:       rec.ExitCode,
		AutoRemove:     rec.AutoRemove,
		Tty:            rec.Tty,
		OpenStdin:      rec.OpenStdin,
		StdinOnce:      rec.StdinOnce,
		Created:        rec.Created,
		Finished:       rec.Finished,
	}
}
