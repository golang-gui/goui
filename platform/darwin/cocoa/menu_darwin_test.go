package cocoa

import (
	"reflect"
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/golang-gui/goui/mlang"
	"github.com/golang-gui/goui/platform/common"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/appkit"
	. "github.com/golang-gui/goui/platform/darwin/frameworks/foundation"
)

func TestNativeApplicationMenuTitles(t *testing.T) {
	previous := mlang.Language()
	t.Cleanup(func() { _ = mlang.SetLanguage(previous) })
	for _, tc := range []struct {
		language string
		want     [4]string
	}{
		{"en", [4]string{"Hide App 50%", "Hide Others", "Show All", "Quit App 50%"}},
		{"zh-Hans-CN", [4]string{"隐藏 App 50%", "隐藏其他", "全部显示", "退出 App 50%"}},
		{"ja-JP", [4]string{"App 50%を非表示", "ほかを非表示", "すべてを表示", "App 50%を終了"}},
		{"es", [4]string{"Hide App 50%", "Hide Others", "Show All", "Quit App 50%"}},
	} {
		if err := mlang.SetLanguage(tc.language); err != nil {
			t.Fatal(err)
		}
		if got := defaultMenuTitles("App 50%"); got != tc.want {
			t.Fatalf("%s: 默认项=%q，期望 %q", tc.language, got, tc.want)
		}
	}
}

func TestNativeApplicationMenuProjection(t *testing.T) {
	items := []common.MenuItem{{ID: 1, Enabled: false, Submenu: true, Children: []common.MenuItem{
		{ID: 2, Enabled: true, AppMenuOrder: 2},
		{ID: 3, Separator: true},
		{ID: 4, Enabled: true, Submenu: true, AppMenuOrder: 1, Children: []common.MenuItem{{ID: 5, Enabled: true}}},
	}}}
	before := cloneMenuItems(items)
	regular, app, err := projectMenuItems(items)
	if err != nil || len(regular) != 0 || len(app) != 2 || app[0].ID != 4 || app[1].ID != 2 || len(app[0].Children) != 1 || app[0].Children[0].ID != 5 {
		t.Fatalf("迁移结果错误：regular=%+v app=%+v err=%v", regular, app, err)
	}
	if app[0].Enabled || app[1].Enabled || app[0].Children[0].Enabled || !reflect.DeepEqual(before, items) {
		t.Fatal("迁移丢失禁用祖先或改写了来源模型")
	}
	app[0].Children[0].Title = "changed"
	if !reflect.DeepEqual(before, items) {
		t.Fatal("迁移子树与输入共享可变切片")
	}
	items[0].Enabled = true
	items[0].Children = append(items[0].Children, common.MenuItem{ID: 6, Title: "Keep", Enabled: true})
	regular, app, err = projectMenuItems(items)
	if err != nil || len(regular) != 1 || len(regular[0].Children) != 1 || regular[0].Children[0].ID != 6 || !app[0].Children[0].Enabled {
		t.Fatalf("原位置分隔线或可用性错误：%+v %+v %v", regular, app, err)
	}
	for _, mutate := range []struct {
		name string
		f    func([]common.MenuItem)
	}{
		{"重复顺序", func(v []common.MenuItem) { v[0].Children[0].AppMenuOrder = 1 }},
		{"负数", func(v []common.MenuItem) { v[0].Children[0].AppMenuOrder = -1 }},
		{"分隔线", func(v []common.MenuItem) { v[0].Children[1].AppMenuOrder = 3 }},
		{"重叠子树", func(v []common.MenuItem) { v[0].Children[2].Children[0].AppMenuOrder = 3 }},
		{"重复身份", func(v []common.MenuItem) { v[0].Children[0].ID = 1 }},
	} {
		t.Run(mutate.name, func(t *testing.T) {
			v := cloneMenuItems(items)
			mutate.f(v)
			if _, _, err := projectMenuItems(v); err == nil {
				t.Fatal("接受了无效描述")
			}
		})
	}
	copy := cloneMenuItems(items)
	copy[0].Children[0].AppMenuOrder = 3
	if sameMenuStructure(items, copy) {
		t.Fatal("迁移顺序变化未视为结构变化")
	}
}

func TestNativeApplicationMenuShortcuts(t *testing.T) {
	leaf := common.MenuItem{ID: 2, Enabled: true, AppMenuOrder: 1, Shortcut: common.MenuShortcut{Key: common.KeyS, Modifiers: common.ModifierCommand}}
	items := []common.MenuItem{{ID: 1, Enabled: true, Submenu: true, Children: []common.MenuItem{leaf}}}
	_, app, err := projectMenuItems(items)
	if err != nil {
		t.Fatal(err)
	}
	m := nativeMenu{menuSnapshot: menuSnapshot{items: items, appMenu: 12, appItems: app, parents: map[objc.ID]uint64{11: 1}}}
	if !m.shortcutInMenu(Cast[NSMenu](12), common.KeyS, common.ModifierCommand) || m.shortcutInMenu(Cast[NSMenu](11), common.KeyS, common.ModifierCommand) {
		t.Fatal("迁移项未使用实际原生菜单位置")
	}
	if !menuItemEnabled(items, 2, true) || menuItemEnabled(items, 0, true) || menuItemEnabled(items, 99, true) {
		t.Fatal("业务项校验错误")
	}
	items[0].Enabled = false
	if menuItemEnabled(items, 2, true) {
		t.Fatal("业务项校验绕过了禁用祖先")
	}
	m.update(items)
	if m.shortcutInMenu(Cast[NSMenu](12), common.KeyS, common.ModifierCommand) {
		t.Fatal("状态更新后仍使用旧的应用菜单快捷键可用性")
	}
}

func TestNativeMenuSnapshotStructure(t *testing.T) {
	a := []common.MenuItem{{ID: 1, Submenu: true, Children: []common.MenuItem{{ID: 2, Title: "Old"}}}}
	b := cloneMenuItems(a)
	b[0].Children[0].Title = "New"
	b[0].Children[0].Enabled = true
	if !sameMenuStructure(a, b) || a[0].Children[0].Title != "Old" {
		t.Fatal("状态更新被当作结构变化或副本共享了可变子切片")
	}
	b[0].Children[0].ID = 3
	if sameMenuStructure(a, b) {
		t.Fatal("项身份替换未判为结构变化")
	}
	b = cloneMenuItems(a)
	b[0].Children[0].Submenu = true
	if sameMenuStructure(a, b) {
		t.Fatal("空子菜单与叶项未区分")
	}
}

func TestNativeMenuShortcutConversion(t *testing.T) {
	for _, tc := range []struct {
		name      string
		key       common.Key
		modifiers common.Modifiers
		text      string
		mask      int
	}{
		{"字母", common.KeyS, common.ModifierCommand, "s", 1 << 20},
		{"组合修饰", common.Key1, common.ModifierCommand | common.ModifierShift | common.ModifierControl | common.ModifierOption, "1", 1<<20 | 1<<17 | 1<<18 | 1<<19},
		{"F1", common.KeyF1, 0, "\uf704", 0},
		{"F24", common.KeyF24, 0, "\uf71b", 0},
		{"左方向", common.KeyArrowLeft, 0, "\uf702", 0},
		{"退格", common.KeyBackspace, 0, "\b", 0},
		{"向前删除", common.KeyDelete, 0, "\x7f", 0},
		{"回车", common.KeyEnter, 0, "\r", 0},
		{"无等价键", common.KeyUnknown, common.ModifierCommand, "", 0},
		{"不合并Alt", common.KeyS, common.ModifierAlt, "", 0},
		{"不合并Super", common.KeyS, common.ModifierSuper, "", 0},
		{"不合并Win", common.KeyS, common.ModifierWin, "", 0},
		{"不合并AltGraph", common.KeyS, common.ModifierAltGraph, "", 0},
		{"不混淆数字键盘", common.KeyNumpad1, 0, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text, mask := nativeMenuShortcut(common.MenuShortcut{Key: tc.key, Modifiers: tc.modifiers})
			if text != tc.text || int(mask) != tc.mask {
				t.Fatalf("转换结果 %q/%x，期望 %q/%x", text, mask, tc.text, tc.mask)
			}
		})
	}
}

func TestNativeMenuShortcutUsesCurrentMenuAndAncestors(t *testing.T) {
	leaf := common.MenuItem{ID: 2, Enabled: true, Shortcut: common.MenuShortcut{Key: common.KeyS, Modifiers: common.ModifierCommand}}
	m := nativeMenu{menuSnapshot: menuSnapshot{items: []common.MenuItem{{ID: 1, Enabled: true, Submenu: true, Children: []common.MenuItem{leaf}}}, parents: map[objc.ID]uint64{10: 0, 11: 1}}}
	if !m.shortcutInMenu(Cast[NSMenu](11), common.KeyS, common.ModifierCommand) {
		t.Fatal("已登记等价键未匹配")
	}
	if m.shortcutInMenu(Cast[NSMenu](10), common.KeyS, common.ModifierCommand) || m.shortcutInMenu(Cast[NSMenu](12), common.KeyS, common.ModifierCommand) {
		t.Fatal("等价键抢占了其他菜单或基本应用菜单")
	}
	if m.shortcutInMenu(Cast[NSMenu](11), common.KeyS, common.ModifierControl) {
		t.Fatal("修饰位未精确匹配")
	}
	m.items[0].Enabled = false
	if m.shortcutInMenu(Cast[NSMenu](11), common.KeyS, common.ModifierCommand) {
		t.Fatal("禁用祖先仍匹配")
	}
	m.items[0].Enabled = true
	m.items[0].Children[0].Shortcut.Key = common.KeyF6
	if m.shortcutInMenu(Cast[NSMenu](11), common.KeyS, common.ModifierCommand) || !m.shortcutInMenu(Cast[NSMenu](11), common.KeyF6, common.ModifierCommand) {
		t.Fatal("原位更新仍使用旧等价键")
	}
}
