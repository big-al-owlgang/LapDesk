package main

// Work-area coordinates include the taskbar's offset on the left or top.
// All four values and the resulting window dimensions are in the same
// coordinate space Windows supplies to this process.
type screenRect struct{ left, top, right, bottom int32 }

func (r screenRect) initialWindow() (x, y, width, height int) {
	w, h := int(r.right-r.left), int(r.bottom-r.top)
	if w <= 0 || h <= 0 {
		return 0, 0, 1110, 780
	}
	width, height = min(w, 1110), min(h, 780)
	return int(r.left) + (w-width)/2, int(r.top) + (h-height)/2, width, height
}

func (r screenRect) reminderOrigin(w, h int32, task bool) (int32, int32) {
	x := max(r.left, r.right-w-18)
	y := max(r.top, r.bottom-h-18)
	if !task {
		y = min(y, r.top+18)
	} else if r.bottom-r.top < 2*h+54 && r.right-r.left >= 2*w+54 {
		// Leave room at the top right for a return or work question.
		x = r.left + 18
	}
	return x, y
}
