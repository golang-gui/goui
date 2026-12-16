package sdk

import "github.com/golang-gui/goui/platform/android/libs/jni"

type MotionEvent jni.Object

var motion struct {
	action, flags, meta, device, count, pointerID, tool, x, y jni.Method
}

func initMotionEvent(env jni.Env) (jni.Object, error) {
	return bindClass(env, "android/view/MotionEvent", []methodBinding{
		{"getAction", "()I", &motion.action},
		{"getFlags", "()I", &motion.flags},
		{"getMetaState", "()I", &motion.meta},
		{"getDeviceId", "()I", &motion.device},
		{"getPointerCount", "()I", &motion.count},
		{"getPointerId", "(I)I", &motion.pointerID},
		{"getToolType", "(I)I", &motion.tool},
		{"getX", "(I)F", &motion.x},
		{"getY", "(I)F", &motion.y},
	})
}

type Motion struct {
	Action, Flags, Meta, Device int32
	Pointers                    []MotionPointer
}
type MotionPointer struct {
	ID, Tool int32
	X, Y     float32
}

// Read copies the current sample before Android recycles the MotionEvent.
func (m MotionEvent) Read(env jni.Env) (Motion, error) {
	var sample Motion
	event := jni.Object(m)
	var count int32
	for _, field := range []struct {
		method jni.Method
		dest   *int32
	}{
		{motion.action, &sample.Action}, {motion.flags, &sample.Flags}, {motion.meta, &sample.Meta}, {motion.device, &sample.Device}, {motion.count, &count},
	} {
		*field.dest = env.CallIntMethodA(event, field.method)
		if err := env.Exception(); err != nil {
			return Motion{}, err
		}
	}
	sample.Pointers = make([]MotionPointer, count)
	for i := range sample.Pointers {
		p := &sample.Pointers[i]
		index := jni.Int(int32(i))
		p.ID = env.CallIntMethodA(event, motion.pointerID, index)
		if err := env.Exception(); err != nil {
			return Motion{}, err
		}
		p.Tool = env.CallIntMethodA(event, motion.tool, index)
		if err := env.Exception(); err != nil {
			return Motion{}, err
		}
		p.X = env.CallFloatMethodA(event, motion.x, index)
		if err := env.Exception(); err != nil {
			return Motion{}, err
		}
		p.Y = env.CallFloatMethodA(event, motion.y, index)
		if err := env.Exception(); err != nil {
			return Motion{}, err
		}
	}
	return sample, nil
}
