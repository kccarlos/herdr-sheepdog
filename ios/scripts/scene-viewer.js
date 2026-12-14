// The scene's window on the Mac, made fresh each run: a plain window with a
// WebKit view at a fixed place and size on the menu-bar screen. Compiled twice
// (osacompile -s -l JavaScript): "Scene Page.app" shows scene.html, "Scene
// Video.app" plays video.html (muted, no click needed). Nothing is restored
// from an earlier run, unlike Safari.
ObjC.import('Cocoa');
ObjC.import('WebKit');
var dir = $.NSHomeDirectory().js + '/screen-scene/';
var video = $.NSBundle.mainBundle.bundlePath.js.indexOf('Video') >= 0;
var win, screen = '';
function target() {
  var s = $.NSScreen.screens.objectAtIndex(0).visibleFrame;
  // Below the top 250 points, where the viewers' own controls sit on the phone.
  var w = Math.min(520, s.size.width - 100), h = Math.min(video ? 360 : 1300, s.size.height - 260);
  var top = s.origin.y + s.size.height - 250;
  return $.NSMakeRect(s.origin.x + 90, top - h, w, h);
}
function note() {
  var s = $.NSScreen.screens.objectAtIndex(0).frame, f = win.frame;
  $(['screen', s.size.width, s.size.height, 'window', f.origin.x, f.origin.y, f.size.width, f.size.height].join(' '))
    .writeToFileAtomicallyEncodingError(dir + (video ? 'video' : 'page') + '-geometry.txt', true, 4, null);
}
function run() {
  var cfg = $.WKWebViewConfiguration.alloc.init;
  cfg.mediaTypesRequiringUserActionForPlayback = 0;
  win = $.NSWindow.alloc.initWithContentRectStyleMaskBackingDefer(target(), 15, 2, false);
  win.releasedWhenClosed = false;
  win.title = video ? 'Scene video' : 'Scene page';
  var web = $.WKWebView.alloc.initWithFrameConfiguration(win.contentView.bounds, cfg);
  web.autoresizingMask = 18;
  win.contentView.addSubview(web);
  web.loadFileURLAllowingReadAccessToURL($.NSURL.fileURLWithPath(dir + (video ? 'video.html' : 'scene.html')), $.NSURL.fileURLWithPath(dir));
  win.makeKeyAndOrderFront(null);
  $.NSApplication.sharedApplication.activateIgnoringOtherApps(true);
  note();
}
// The Mac moves windows when the session's virtual display arrives: put this
// one back then, and only then, so the scene's own window drag stays.
function idle() {
  var s = $.NSScreen.screens.objectAtIndex(0).frame.size, now = s.width + 'x' + s.height;
  if (now !== screen) {
    screen = now;
    win.setFrameDisplay(target(), true);
    note();
  }
  return 0.5;
}
