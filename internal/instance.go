package internal

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/viper"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/leaderelection"
	"k8s.io/client-go/tools/leaderelection/resourcelock"
	"k8s.io/klog"

	"github.com/joyrex2001/kubedock/internal/backend"
	"github.com/joyrex2001/kubedock/internal/model"
	"github.com/joyrex2001/kubedock/internal/restore"
)

// instanceStore keeps the records of an instance with a stable id; nil
// without --instance-id.
var instanceStore *restore.Store

// instanceShutdownTimeout bounds how long kubedock waits on exit for the
// requests in flight, and then for releasing its lease.
const instanceShutdownTimeout = 15 * time.Second

// runInstance runs kubedock as the instance with the given stable id: it
// serves only while it holds the lease kubedock-<id>, restores the
// containers of the instance before it serves, and on exit or a lost lease
// stops without removing them. The lease identity is the host name (the
// pod name), so a kubedock restarted in the same pod takes the lease over
// at once, and a new pod waits until the old one released it or it
// expired. It does not return.
func runInstance(cli kubernetes.Interface, kub backend.Backend, id string) {
	db, err := model.New()
	if err != nil {
		klog.Fatalf("error instantiating database: %s", err)
	}
	ns := viper.GetString("kubernetes.namespace")
	instanceStore = restore.NewStore(cli, ns, id, db)

	host, err := os.Hostname()
	if err != nil {
		klog.Fatalf("error getting host name: %s", err)
	}

	srvCtx, srvCancel := context.WithCancel(context.Background())
	leCtx, leCancel := context.WithCancel(context.Background())
	served := make(chan struct{})
	released := make(chan struct{})

	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	go func() {
		c := getExitCode(<-sigc)
		klog.Infof("exit signal recieved, stopping instance %s without removing its containers", id)
		srvCancel()
		select {
		case <-served:
		case <-time.After(instanceShutdownTimeout):
			klog.Warningf("timeout waiting for requests in flight")
		}
		leCancel()
		select {
		case <-released:
		case <-time.After(instanceShutdownTimeout):
			klog.Warningf("timeout releasing lease")
		}
		os.Exit(c)
	}()

	lock := &resourcelock.LeaseLock{
		LeaseMeta: metav1.ObjectMeta{
			Name:      "kubedock-" + id,
			Namespace: ns,
		},
		Client: cli.CoordinationV1(),
		LockConfig: resourcelock.ResourceLockConfig{
			Identity: host + "/" + id,
		},
	}

	ready := lockTimeoutHandler()
	go func() {
		defer close(released)
		leaderelection.RunOrDie(leCtx, leaderelection.LeaderElectionConfig{
			Lock:            lock,
			ReleaseOnCancel: true,
			LeaseDuration:   60 * time.Second,
			RenewDeadline:   15 * time.Second,
			RetryPeriod:     5 * time.Second,
			Callbacks: leaderelection.LeaderCallbacks{
				OnStartedLeading: func(ctx context.Context) {
					ready <- struct{}{}
					ctx, stop := context.WithCancel(ctx)
					defer stop()
					go func() {
						select {
						case <-srvCtx.Done():
							stop()
						case <-ctx.Done():
						}
					}()
					run(ctx, kub)
					close(served)
				},
				OnStoppedLeading: func() {
					if srvCtx.Err() != nil {
						return
					}
					// Another process may take the lease and restore the
					// containers: leave them, and stop serving.
					klog.Errorf("lost lease of instance %s, exiting without removing its containers", id)
					os.Exit(1)
				},
				OnNewLeader: func(identity string) {
					klog.V(3).Infof("instance %s served by: %s", id, identity)
				},
			},
		})
	}()
	select {}
}

// restoreInstance restores the containers of the instance, and from then
// on keeps its records up to date. With --prune-start, the records are
// removed instead, as are the resources (see run).
func restoreInstance(kub backend.Backend) {
	db, err := model.New()
	if err != nil {
		klog.Fatalf("error instantiating database: %s", err)
	}
	if viper.GetBool("prune-start") {
		klog.Info("pruning the records of this instance")
		if err := instanceStore.DeleteAll(); err != nil {
			klog.Errorf("error pruning records: %s", err)
		}
	} else {
		err := instanceStore.Restore(kub, restore.Options{
			ReverseProxy: viper.GetBool("reverse-proxy") && !viper.GetBool("port-forward"),
			PortForward:  viper.GetBool("port-forward"),
		})
		if err != nil {
			klog.Fatalf("error restoring instance: %s", err)
		}
	}
	db.SetStore(instanceStore)
}
