// Renders an HTML card to a PNG of an exact pixel size with WebKit.
//
// Usage: swift og/render.swift og/card.html site/og.png
//
// The page is rendered at twice the target size and scaled down, so text and
// thin strokes are smooth at the final size whatever the screen's scale.

import AppKit
import WebKit

let width = 1200
let height = 630

let args = CommandLine.arguments
guard args.count == 3 else {
  FileHandle.standardError.write("usage: swift render.swift <input.html> <output.png>\n".data(using: .utf8)!)
  exit(2)
}
let input = URL(fileURLWithPath: args[1]).standardizedFileURL
let output = URL(fileURLWithPath: args[2]).standardizedFileURL

func fail(_ message: String) -> Never {
  FileHandle.standardError.write("render: \(message)\n".data(using: .utf8)!)
  exit(1)
}

final class Renderer: NSObject, WKNavigationDelegate {
  let view = WKWebView(frame: NSRect(x: 0, y: 0, width: width, height: height))

  func start() {
    view.navigationDelegate = self
    view.loadFileURL(input, allowingReadAccessTo: input.deletingLastPathComponent())
  }

  func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
    // Wait for fonts before taking the picture.
    webView.evaluateJavaScript("document.fonts.ready.then(() => true)") { _, _ in
      let config = WKSnapshotConfiguration()
      config.rect = NSRect(x: 0, y: 0, width: width, height: height)
      config.snapshotWidth = NSNumber(value: width * 2)
      webView.takeSnapshot(with: config) { image, error in
        guard let image else { fail("snapshot: \(error?.localizedDescription ?? "unknown error")") }
        self.write(image)
        exit(0)
      }
    }
  }

  func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
    fail("load: \(error.localizedDescription)")
  }

  func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
    fail("load: \(error.localizedDescription)")
  }

  // Scales the snapshot to the target size and writes it as an opaque sRGB PNG.
  func write(_ image: NSImage) {
    guard let source = image.cgImage(forProposedRect: nil, context: nil, hints: nil) else {
      fail("could not read snapshot")
    }
    guard let sRGB = CGColorSpace(name: CGColorSpace.sRGB),
      let context = CGContext(
        data: nil, width: width, height: height, bitsPerComponent: 8, bytesPerRow: 0,
        space: sRGB, bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue)
    else { fail("could not allocate bitmap") }
    context.interpolationQuality = .high
    context.draw(source, in: CGRect(x: 0, y: 0, width: width, height: height))

    guard let scaled = context.makeImage(),
      let destination = CGImageDestinationCreateWithURL(output as CFURL, "public.png" as CFString, 1, nil)
    else { fail("could not create PNG") }
    CGImageDestinationAddImage(destination, scaled, nil)
    guard CGImageDestinationFinalize(destination) else { fail("could not write \(output.path)") }
  }
}

let app = NSApplication.shared
app.setActivationPolicy(.prohibited)
let renderer = Renderer()
renderer.start()
app.run()
