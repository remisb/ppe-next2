package main

import (
	"context"
	"fmt"
	"io"

	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/launcher"
)

// publishApp is api -publish-app: the build, a tar of its dist/ with its
// app.json, read from in and published to the files store as -version, as
// the system (launcher.Service.Publish): -channel is pointed at it, and
// Stable too when the app has none yet. Publishing a version again only
// points the channel (and puts back files the store lost).
func publishApp(ctx context.Context, svc services, cfg config, in io.Reader, out io.Writer) error {
	v, err := svc.launcher.Publish(ctx, kit.Principal{Kind: kit.PrincipalSystem}, launcher.PublishParams{
		Slug: cfg.PublishApp, Version: cfg.PublishVersion, Commit: cfg.PublishCommit, Channel: cfg.PublishChannel,
	}, in)
	if err != nil {
		return fmt.Errorf("publish %s %s: %w", cfg.PublishApp, cfg.PublishVersion, err)
	}
	// The tar reader stops at the end-of-archive marker, before the padding
	// tar adds to fill its last record (up to 10 KiB). Read it, so the writer
	// (make's tar, e2e's Node) never writes to a closed stdin: on Linux that
	// is an EPIPE, or a SIGPIPE that pipefail turns into a failed publish.
	if _, err := io.Copy(io.Discard, in); err != nil {
		return fmt.Errorf("publish %s %s: reading the rest of the build: %w", cfg.PublishApp, cfg.PublishVersion, err)
	}
	where := cfg.AppsURL + "/" + cfg.PublishApp + "/"
	if cfg.PublishChannel != "" && cfg.PublishChannel != launcher.ChannelStable {
		where = cfg.AppsURL + "/" + cfg.PublishApp + "/~" + cfg.PublishChannel + "/"
	}
	if cfg.AppsURL == "" {
		where = "stored, served nowhere until API_APPS_URL is set"
	}
	_, err = fmt.Fprintf(out, "published %s %s (%s, %d files, %d bytes): %s\n", cfg.PublishApp, v.Version, v.Profile, v.Files, v.Bytes, where)
	return err
}

// pruneApps is api -prune-apps: the versions no channel opens beyond each
// app's newest five removed, with their files (launcher.Service.Prune, which
// the upkeep also runs).
func pruneApps(ctx context.Context, svc services, out io.Writer) error {
	n, err := svc.launcher.Prune(ctx)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%d versions pruned\n", n)
	return err
}
