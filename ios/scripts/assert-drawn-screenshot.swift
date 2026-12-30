import CoreGraphics
import Darwin
import Foundation
import ImageIO
import Vision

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
guard (1..<(width * height)).contains(where: { pixels[$0] != firstPixel }) else { exit(1) }

// SwiftUI can call onAppear while the simulator still shows the presenting page.
// Check the actual saved frame, including sheets pushed over another sheet.
let sheetText = [
    "calendar-find-time": ["firstday"],
    "calendar-repeat-custom": ["frequency"],
    "calendar-share-sheet": ["sharedwith"],
    "calendar-sheet": ["personal"],
    "chat-call-choose": ["whotocall"],
    "chat-members": ["members"],
    "circle-join-offer": ["sharewith"],
    "circle-relationship": ["relationship"],
    "coding-assign": ["assignwork"],
    "coding-handoff": ["handoff"],
    "coding-hooks": ["reportinghooks"],
    "coding-order": ["editprojects"],
    "coding-project-open": ["folder"],
    "coding-project-settings": ["projectsettings"],
    "coding-project-suggested": ["newproject"],
    "finance-paystub-entry": ["typeinapaystub"],
    // The title and receipt number are already visible halfway through presentation.
    "finance-receipt-entry": ["cardlastdigits"],
    "finance-sharing-all": ["whattheysee"],
    "finance-tax-form-entry": ["correctedform"],
    "goal-when-editor": ["ownpace"],
    "health-setup": ["copyyourhealth"],
    "journal-write": ["youroriginal"],
    "location-checkin": ["checkinhere"],
    "location-person-card": ["yourmother"],
    "passwords-editor": ["editlogin"],
    "passwords-generator": ["generatedpassword"],
    "passwords-setup": ["chooseapassphrase"],
    "person-card": ["yourmother"],
    "person-card-full": ["yourmother"],
    "person-card-unlinked": ["linkacontact"],
    "photos-change-date": ["save", "changedate"],
    "photos-document-viewer": ["keptdocument"],
    "photos-filter-dates": ["dates"],
    "photos-location": ["cancel", "changelocation"],
    "photos-new-circle-album": ["newalbumfor"],
    "photos-share": ["sharealbum"],
    "photos-share-stop": ["stopsharingwith"],
    "photos-shared-info": ["sharedby"],
    "photos-viewer-described": ["changedate"],
    "photos-viewer-failed": ["done", "couldnot"],
    "photos-viewer-info": ["changedate"],
    "provider-billing-check": ["pricesfromthebill"],
    "settings-sign-out": ["signoutof"],
    "shopping-add-alike": ["isitoneofthese"],
    "shopping-add-similar": ["addanitem"],
    "shopping-add-store": ["addanitem"],
    "shopping-cart": ["yourcart"],
    "shopping-import": ["import"],
    "shopping-item": ["changepicture"],
    "skill-share-sheet": ["shareaskill"],
    "tab-bar-edit": ["inthetabbar"],
]
var screenName = screenshotName
for prefix in ["ipad-", "sideways-"] where screenName.hasPrefix(prefix) {
    screenName.removeFirst(prefix.count)
}
for suffix in ["-largest-text", "-light", "-dark"] where screenName.hasSuffix(suffix) {
    screenName.removeLast(suffix.count)
}
guard let expectedText = sheetText[screenName] else { exit(0) }
// Vision can block longer than the entire retry window on a busy host.
let remainingSeconds = UInt32(ProcessInfo.processInfo.environment["SCREENSHOT_CHECK_SECONDS"] ?? "") ?? 30
alarm(max(1, min(30, remainingSeconds)))
let request = VNRecognizeTextRequest()
request.recognitionLevel = .accurate
request.recognitionLanguages = ["en-US"]
do {
    try VNImageRequestHandler(cgImage: image, orientation: isSideways ? .left : .up).perform([request])
    let words = (request.results ?? []).compactMap { $0.topCandidates(1).first?.string }.joined()
    let normalized = words.lowercased().filter { $0.isLetter || $0.isNumber }
    guard expectedText.allSatisfy({ normalized.contains($0) }) else {
        fputs("Missing sheet text \(expectedText) in \(screenshotName). Recognized \(words)\n", stderr)
        exit(3)
    }
} catch {
    fputs("Cannot inspect \(screenshotName): \(error.localizedDescription)\n", stderr)
    exit(2)
}
