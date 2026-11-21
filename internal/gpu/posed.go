package gpu

import "github.com/egoist/mygo/internal/scene"

// cutInFrame reports whether op, an OpPushClip under a transform, is cut
// in the frame as a clip without one: scene.MovedClipOp folds a transform
// that only scales it, by positive amounts, and moves it into its
// rectangle (uniformly when its corners are rounded; nothing masks it).
// Drawing posed with it (an element posed every frame of an animation,
// AnimatePose, a hero's flight) then needs no mask of the clips around it
// (markEnclosing), which would be rasterized on the CPU every frame.
func cutInFrame(op *scene.Op) bool {
	return op.Transform.Set && !scene.MovedClipOp(op).Transform.Set
}

// reshapesOwn reports whether what op draws is reshaped by more than its
// own transform: a glyph's of its own, which a clip posed as op is does
// not hold as drawing without a transform.
func (b *Builder) reshapesOwn(s *scene.Scene, op *scene.Op) bool {
	o := *op
	o.Transform = scene.Affine{}
	return scene.Reshaped(s, &o)
}
