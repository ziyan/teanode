import CoreGraphics
import Foundation
import ImageIO

guard CommandLine.arguments.count == 3 else {
    fputs("Provide the screenshot name and PNG path.\n", stderr)
    exit(2)
}

let screenshotName = CommandLine.arguments[1]
let screenshotURL = URL(fileURLWithPath: CommandLine.arguments[2])
guard let source = CGImageSourceCreateWithURL(screenshotURL as CFURL, nil),
    let image = CGImageSourceCreateImageAtIndex(source, 0, nil)
else {
    fputs("Cannot read \(screenshotName).\n", stderr)
    exit(2)
}

// Leave out the status bar. Before rotation it can run along the right edge.
let isSideways = screenshotName.hasPrefix("ipad-sideways-") && image.width < image.height
let width = isSideways ? image.width - image.width / 20 : image.width
let height = isSideways ? image.height : image.height - image.height / (screenshotName.contains("ipad") ? 20 : 14)
guard let context = CGContext(
    data: nil, width: width, height: height, bitsPerComponent: 8, bytesPerRow: width * 4,
    space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue),
    let pixels = context.data?.assumingMemoryBound(to: UInt32.self)
else {
    fputs("Cannot inspect \(screenshotName).\n", stderr)
    exit(2)
}

// The bitmap context starts at the lower left, so the status bar is clipped.
context.draw(image, in: CGRect(x: 0, y: 0, width: image.width, height: image.height))
let firstPixel = pixels[0]
for index in 1..<(width * height) where pixels[index] != firstPixel {
    exit(0)
}
exit(1)
