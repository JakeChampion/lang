# The keys of an input method for a screen reader

This module gives an accessibility service, such as TalkBack, the keys of an input method of `std/android/ime`. The app draws its keys, so the service finds no key without this module.

## Model

The app calls `publish` with the items that its view shows. Each `android.AccessItem` has an id, a rectangle in the pixels of the view, a text and its actions. The service reads the text of the item under the finger, and it moves its focus from item to item.

A click of the service on an item comes to the app as `Acted` of `std/android/ime`, with the id of the item and `android.ACCESS_CLICK`. A long click comes with `android.ACCESS_LONG_CLICK`. The service does not send a touch of the finger then, so the app does the work of the key at that event.

An item with `android.ACCESS_KEY` is a key of a keyboard. The settings of TalkBack tell how the person types such a key: when the finger goes up, or with a double tap. Android 9 does not have this mark, and each key then needs a double tap.

The view class of the app needs two more native methods:

| Java method | Function |
|---|---|
| `android.view.accessibility.AccessibilityNodeProvider getAccessibilityNodeProvider()` | `provider` |
| `boolean onHoverEvent(android.view.MotionEvent)` | `hovered` |

The module declares the class `dev.fern.android.KeyTree`, so the APK of an app that imports this module holds it.

## Contracts

Call `publish` on the loop thread, in a step, after a change of the keys. It is true when the items went to the main thread. The app compares the items with the last ones: each call sends them. The id of an item is 0 or more, and each id appears once.

`provider` and `hovered` run on the main thread, in the native methods of the view.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<the view>>

<<the nodes>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module gives an accessibility service the keys of an input method.
import "std/android";
import "std/jni";
import "std/android/ime";
```

### `the view`

```fern
<<the view>>=
// Gives the service the items `items` of the view of the keys. `class_name`
// is the service class of the input method, such as "dev.example.Keys".
pub function publish(ctx: usize, class_name: string, items: android.AccessItem[]): boolean {
  return ime.send_items(ctx, class_name, items);
}

// The getAccessibilityNodeProvider of the view. It is 0, which is null,
// before the first items.
pub function provider(e: jni.Env, view: usize): usize {
  return android.tree_provider(ime.tree_of(e, view), e).ref;
}

// The onHoverEvent of the view, with its MotionEvent.
pub function hovered(e: jni.Env, view: usize, motion: usize): u8 {
  return if (ime.hovered(e, view, motion)) { 1u8 } else { 0u8 };
}
```

### `the nodes`

The service calls these methods on the main thread.

```fern
<<the nodes>>=
@jni("dev.fern.android.KeyTree extends android.view.accessibility.AccessibilityNodeProvider", "android.view.accessibility.AccessibilityNodeInfo createAccessibilityNodeInfo(int)")
pub function node(e: jni.Env, thiz: usize, id: i32): usize {
  return android.item_node(ime.tree_of(e, thiz), e, id).ref;
}

@jni("dev.fern.android.KeyTree", "android.view.accessibility.AccessibilityNodeInfo findFocus(int)")
pub function focus(e: jni.Env, thiz: usize, kind: i32): usize {
  return android.focused_node(ime.tree_of(e, thiz), e, kind).ref;
}

@jni("dev.fern.android.KeyTree", "boolean performAction(int, int, android.os.Bundle)")
pub function action(e: jni.Env, thiz: usize, id: i32, action: i32, args: usize): u8 {
  return if (ime.acted(e, thiz, id, action, args)) { 1u8 } else { 0u8 };
}
```
