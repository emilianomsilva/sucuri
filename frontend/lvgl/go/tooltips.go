package main

import "strings"

func (a *App) ensureTooltipOverlay() *Overlay {
	if a.tooltipOverlay != nil {
		return a.tooltipOverlay
	}
	o := OpenOverlay("tooltip")
	if o == nil {
		return nil
	}
	for _, id := range []string{"root", "tooltip_panel", "tooltip_label"} {
		if obj := o.Obj(id); obj != nil {
			SetClickable(obj, false)
			SetScrollable(obj, false)
		}
	}
	if panel := o.Obj("tooltip_panel"); panel != nil {
		SetHidden(panel, true)
	}
	a.tooltipOverlay = o
	return o
}

func (a *App) hideTooltip() {
	if a.tooltipOverlay != nil {
		if panel := a.tooltipOverlay.Obj("tooltip_panel"); panel != nil {
			SetHidden(panel, true)
		}
	}
	a.tooltipTarget = nil
	a.tooltipText = ""
	a.tooltipShown = false
}

func (a *App) tooltipTextFor(target Obj) string {
	for t := target; t != nil; t = ParentObj(t) {
		if !IsButtonObj(t) {
			continue
		}
		if name := strings.TrimSpace(ObjName(t)); name != "" {
			if txt := strings.TrimSpace(TranslateText(name)); txt != "" {
				return txt
			}
		}
		if lbl := strings.TrimSpace(ObjLabelText(t)); lbl != "" {
			txt := strings.TrimSpace(TranslateText(lbl))
			switch txt {
			case "×":
				return "Clear"
			case "▾":
				return "Collapse section"
			case "▸":
				return "Expand section"
			case "!":
				return ""
			}
			if txt != "" {
				return txt
			}
		}
	}
	return ""
}

func (a *App) showTooltipAt(target Obj, text string, x, y int) {
	if text == "" || target == nil {
		a.hideTooltip()
		return
	}
	o := a.ensureTooltipOverlay()
	if o == nil {
		return
	}
	panel := o.Obj("tooltip_panel")
	label := o.Obj("tooltip_label")
	if panel == nil || label == nil {
		return
	}
	if !a.tooltipShown || a.tooltipTarget != target || a.tooltipText != text {
		SetLabelText(label, text)
		SetHidden(panel, false)
		UpdateLayout(panel)
		if root := o.Obj("root"); root != nil {
			MoveObjToIndex(root, -1)
		}
	}
	a.tooltipTarget = target
	a.tooltipText = text
	a.tooltipShown = true
	_, _, pw, ph := ObjCoords(panel)
	if pw <= 0 {
		pw = 80
	}
	if ph <= 0 {
		ph = 24
	}
	sw, sh := a.screenSize()
	tx := x + 14
	ty := y + 18
	if tx+pw+4 > sw {
		tx = x - pw - 6
	}
	if ty+ph+4 > sh {
		ty = y - ph - 6
	}
	tx = clampInt(tx, 4, sw-pw-4)
	ty = clampInt(ty, 4, sh-ph-4)
	MoveObj(panel, tx, ty)
}

func (a *App) updateHoverTooltip(x, y int) {
	if a.touchDown || a.resizeDrag != "" || a.tabDragIdx >= 0 || a.dnd.isActive() || a.overlayID == "tooltip" {
		a.hideTooltip()
		return
	}
	root := a.activeFocusRoot()
	if root == nil {
		a.hideTooltip()
		return
	}
	target := HitTest(root, x, y)
	if target == nil {
		a.hideTooltip()
		return
	}
	text := a.tooltipTextFor(target)
	if text == "" {
		a.hideTooltip()
		return
	}
	a.showTooltipAt(target, text, x, y)
}
