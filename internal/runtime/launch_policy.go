package runtime

import (
	"context"
	"fmt"
	"io"
	"runtime"

	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/host"
	"github.com/Nwflower/reims-go/internal/i18n"
)

// CheckLaunchASLR repairs the selected runtime's rule after a data folder
// move and avoids reactivating a version superseded during launch prep.
func CheckLaunchASLR(ctx context.Context, cfg config.Config, qemuPath string, warnings io.Writer) error {
	if runtime.GOOS != "windows" {
		return ctx.Err()
	}
	return checkLaunchASLR(ctx, cfg, qemuPath, warnings, host.ApplyQEMUASLR)
}

func checkLaunchASLR(ctx context.Context, cfg config.Config, qemuPath string, warnings io.Writer, apply func(string, string) error) error {
	if err := RefreshSelection(&cfg); err != nil || !cfg.QEMUASLR {
		return err
	}
	release, err := lockRuntimeDirectories(cfg.RuntimesDir())
	if err != nil {
		return err
	}
	defer release()
	if err := RefreshSelection(&cfg); err != nil || !cfg.QEMUASLR {
		return err
	}
	activePath, err := qemuASLRPath(&cfg)
	if err != nil {
		return err
	}
	if activePath == "" || !samePath(activePath, qemuPath) {
		return i18n.NewCodedError(i18n.EffectiveLocale(cfg.Locale), "E_RUNTIME_CHANGED", "err.runtime_changed", nil, nil)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Opening the VM must not prompt for elevation. Explicitly applying the
	// preference or activating a runtime remains the authorized repair path.
	if err := apply(cfg.RuntimesDir(), activePath); err != nil && warnings != nil {
		fmt.Fprintln(warnings, i18n.T(i18n.EffectiveLocale(cfg.Locale), "runtime.qemu_aslr.warning"), err)
	}
	return nil
}
