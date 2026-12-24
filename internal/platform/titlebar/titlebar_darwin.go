//go:build darwin && cgo

package titlebar

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#import <objc/runtime.h>

static CGFloat pl_x, pl_center, pl_height;
static char pl_observed;

static void pl_place(NSWindow *window) {
	if ((window.styleMask & NSWindowStyleMaskFullScreen) != 0) {
		return;
	}

	NSButton *close = [window standardWindowButton:NSWindowCloseButton];
	NSButton *mini = [window standardWindowButton:NSWindowMiniaturizeButton];
	NSButton *zoom = [window standardWindowButton:NSWindowZoomButton];

	if (close == nil || mini == nil || zoom == nil) {
		return;
	}

	NSView *container = close.superview.superview;

	if (container == nil) {
		return;
	}

	NSRect bounds = container.frame;
	bounds.size.height = pl_height;
	bounds.origin.y = window.frame.size.height - pl_height;
	container.frame = bounds;

	CGFloat space = mini.frame.origin.x - close.frame.origin.x;
	NSArray<NSButton *> *buttons = @[close, mini, zoom];

	for (NSUInteger index = 0; index < buttons.count; index++) {
		NSButton *button = buttons[index];
		CGFloat tall = button.frame.size.height;
		CGFloat bottom = button.superview.isFlipped ? pl_center - tall / 2 : button.superview.frame.size.height - pl_center - tall / 2;
		button.hidden = NO;
		[button setFrameOrigin:NSMakePoint(pl_x + index * space, round(bottom))];
	}
}

static void pl_attach(CFTypeRef viewRef, CGFloat x, CGFloat center, CGFloat height) {
	NSView *view = (__bridge NSView *)viewRef;

	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *window = view.window;

		if (window == nil) {
			return;
		}

		pl_x = x;
		pl_center = center;
		pl_height = height;

		if (objc_getAssociatedObject(window, &pl_observed) == nil) {
			objc_setAssociatedObject(window, &pl_observed, @YES, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
			NSArray<NSNotificationName> *names = @[
				NSWindowDidResizeNotification,
				NSWindowDidExitFullScreenNotification,
				NSWindowDidBecomeKeyNotification,
				NSWindowDidResignKeyNotification,
			];

			for (NSNotificationName name in names) {
				[NSNotificationCenter.defaultCenter addObserverForName:name object:window queue:nil usingBlock:^(NSNotification *note) {
					pl_place((NSWindow *)note.object);
				}];
			}
		}

		pl_place(window);
	});
}
*/
import "C"

const (
	Native = true
	Width  = 64
)

func Attach(view uintptr, x, center, height float32) {
	if view == 0 {
		return
	}

	C.pl_attach(C.CFTypeRef(view), C.CGFloat(x), C.CGFloat(center), C.CGFloat(height))
}
