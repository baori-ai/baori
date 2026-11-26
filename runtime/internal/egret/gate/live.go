package gate

import (
	"context"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// codeSandboxMissing refuses a source target when the connector has no server builder bound.
const codeSandboxMissing = "builder-sandbox-missing"

// run checks the target the desired state runs and gives the release as admitted, with the verified-when-live
// result of a source build. An image target must be one of the release's targets (release-image-not-target) and its
// projection is re-derived from the pulled image. A source target is built by the server builder from the source
// archive the release names, its projection re-derived from the built image, and the made-up case copies and the
// attack fixtures re-run from it (FR-31); a failed build or re-run refuses with its builder code and leaves the
// running release in place.
func (g *Gate) run(ctx context.Context, desired egret.DesiredState, rel releaseDoc) (Admitted, *egret.LiveResult,
	error,
) {
	admitted := Admitted{
		Digest: desired.ReleaseDigest, Environment: g.opts.Environment, Sequence: rel.doc.Sequence,
		Targets: targetsOf(rel.doc),
	}
	if rel.doc.SourceBuild != nil {
		admitted.SourceDigest = string(rel.doc.SourceBuild.Digest)
	}
	if desired.ImageDigest != "" {
		index := slices.IndexFunc(rel.doc.Targets, func(target contract.ReleaseTargetsItem) bool {
			return string(target.Image.Digest) == desired.ImageDigest
		})
		if index < 0 {
			return Admitted{}, nil, chain.Refuse(CodeImageNotTarget)
		}
		image := rel.doc.Targets[index].Image
		ref := image.Registry + "/" + image.Repository + "@" + string(image.Digest)
		return admitted, nil, g.projected(ctx, ref, rel.projection)
	}
	if rel.doc.SourceBuild == nil {
		return Admitted{}, nil, chain.Refuse(CodeImageNotTarget)
	}
	built, live, err := g.build(ctx, desired, rel)
	admitted.Built = built
	return admitted, live, err
}

func (g *Gate) build(ctx context.Context, desired egret.DesiredState, rel releaseDoc) (string, *egret.LiveResult,
	error,
) {
	if g.opts.Builder == nil {
		return "", nil, chain.Refuse(codeSandboxMissing)
	}
	signed := chain.Signed{Digest: desired.ReleaseDigest, Payload: rel.payload, Bundle: rel.bundle}
	result, err := g.opts.Builder.Build(ctx, signed, string(rel.doc.SourceBuild.Digest))
	if err != nil {
		return "", nil, err
	}
	if err := g.projected(ctx, result.Image, rel.projection); err != nil {
		return "", nil, err
	}
	live, err := g.opts.Builder.Verify(ctx, result.Image)
	if err != nil {
		return "", nil, err
	}
	live.ReleaseDigest = desired.ReleaseDigest
	live.At = g.opts.Clock().Unix()
	return result.Image, &live, nil
}

func targetsOf(doc contract.Release) []string {
	out := make([]string, 0, len(doc.Targets))
	for _, target := range doc.Targets {
		out = append(out, string(target.Image.Digest))
	}
	return out
}
