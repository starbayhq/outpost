package components

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/starbayhq/outpost/internal/system"
)

const (
	pathStart = "# >>> outpost PATH >>>"
	pathEnd   = "# <<< outpost PATH <<<"
	pathBlock = pathStart + `
case ":${PATH-}:" in
  *":$HOME/.local/bin:"*) ;;
  *) PATH="$HOME/.local/bin${PATH:+:$PATH}" ;;
esac
case ":${PATH-}:" in
  *":$HOME/.local/share/mise/shims:"*) ;;
  *) PATH="$HOME/.local/share/mise/shims${PATH:+:$PATH}" ;;
esac
export PATH
` + pathEnd + "\n"
)

func manualPATH(reason string) (homeState, error) {
	return homeState{message: "~/.bashrc left unchanged because " + reason +
		". As the developer, add these lines at the top of your Bash startup file:\n" + pathBlock}, nil
}

func (r homeItem) inspectPATH(f system.Facts, user system.User, target string, wasLinked bool) (homeState, error) {
	if !filepath.IsAbs(user.Shell) || filepath.Base(user.Shell) != "bash" {
		return manualPATH("the developer login shell is not Bash")
	}
	if system.IsReport(f) && !wasLinked {
		if ok, err := r.test(f, user, "-f", target, "-a", "-O", target, "-a", "-r", target, "-a", "-s", target); err != nil {
			return homeState{}, err
		} else if ok {
			return r.readPATH(f, user, target)
		}
		// A negative test can mean an empty file. Use the same detailed checks as apply.
	} else if linked, err := r.test(f, user, "-L", target); err != nil {
		return homeState{}, err
	} else if linked {
		return manualPATH("it is a symbolic link")
	}
	exists, err := r.test(f, user, "-e", target)
	if err != nil {
		return homeState{}, err
	}
	if !exists {
		message := r.createMessage() + " with the PATH block. If a suitable file appears first, " +
			"prepend the block and set its mode to 0600.\n" + pathBlock
		return r.planWrite(f, user, target, homeState{action: homeFile, content: pathBlock, message: message})
	}
	if regular, err := r.test(f, user, "-f", target); err != nil {
		return homeState{}, err
	} else if !regular {
		return manualPATH("it is not a regular file")
	}
	if owned, err := r.test(f, user, "-O", target); err != nil {
		return homeState{}, err
	} else if !owned {
		return manualPATH("the developer does not own it")
	}
	return r.readPATH(f, user, target)
}

func (r homeItem) readPATH(f system.Facts, user system.User, target string) (homeState, error) {
	cat := f.DevQuery(user, "cat", "--", target)
	if cat.Code != 0 {
		return homeState{}, r.pathError()
	}
	rest, exact := strings.CutPrefix(cat.Out, pathBlock)
	if strings.Contains(rest, pathStart) || strings.Contains(rest, pathEnd) {
		return manualPATH("it contains unexpected or duplicate PATH markers")
	}
	if exact {
		return homeState{message: "PATH block is present at the top of ~/.bashrc."}, nil
	}
	if len(pathBlock)+len(cat.Out) > system.InspectionLimit {
		return manualPATH("the edited file would exceed the 8 MiB inspection limit")
	}
	return r.planWrite(f, user, target, homeState{
		action: homePATH, content: cat.Out,
		message: "Prepend the PATH block to ~/.bashrc and publish it with mode 0600.\n" + pathBlock,
	})
}

func (r homeItem) editPATH(
	ctx context.Context, s system.System, user system.User, target, original string,
) error {
	stage := filepath.Join(user.Home, ".outpost-"+system.RunID())
	if err := s.DevRun(ctx, user, nil, "mkdir", "-m", "0700", "--", stage); err != nil {
		return fmt.Errorf("cannot create private ~/.bashrc staging directory %q: %w", stage, err)
	}
	temp := filepath.Join(stage, ".bashrc")
	stageError := func(err error) error {
		return fmt.Errorf("~/.bashrc edit stopped. Inspect staging directory %q: %w", stage, err)
	}
	if err := writeNewDeveloperFile(ctx, s, user, temp, []byte(pathBlock+original)); err != nil {
		return stageError(err)
	}
	if err := s.DevRun(ctx, user, nil, "chmod", "0600", "--", temp); err != nil {
		return stageError(err)
	}
	current, err := r.inspect(s, user)
	if err != nil {
		return stageError(err)
	}
	if current.action != homePATH || current.content != original {
		return stageError(errors.New("~/.bashrc changed before publication"))
	}
	if err := s.DevRun(ctx, user, nil, "mv", "-T", "--", temp, target); err != nil {
		return stageError(err)
	}
	if err := s.DevRun(ctx, user, nil, "rmdir", "--", stage); err != nil {
		return fmt.Errorf("~/.bashrc was updated. Inspect staging directory %q: %w", stage, err)
	}
	return nil
}
