import Darwin
import Foundation
import Vision

guard CommandLine.arguments.count == 3 else {
    fputs("Provide the screenshot name and PNG path.\n", stderr)
    exit(1)
}

let screenshotName = CommandLine.arguments[1]
let screenshotFileURL = URL(fileURLWithPath: CommandLine.arguments[2])
let expectedMarkersByScreen = [
    "search-open-settings-page": ["domains", "examplecom"],
    "search-open-agent-page": ["standinginstructions", "keeprepliesshort"],
]
let screenName = ["-largest-text", "-light", "-dark"].reduce(screenshotName) { name, suffix in
    name.hasSuffix(suffix) ? String(name.dropLast(suffix.count)) : name
}
guard let expectedMarkers = expectedMarkersByScreen[screenName] else {
    fputs("No rendered-content assertion for \(screenName).\n", stderr)
    exit(1)
}

let recognitionRequest = VNRecognizeTextRequest()
recognitionRequest.recognitionLevel = .accurate
recognitionRequest.recognitionLanguages = ["en-US"]
recognitionRequest.usesLanguageCorrection = true
do {
    try VNImageRequestHandler(url: screenshotFileURL, options: [:]).perform([recognitionRequest])
    let renderedText = (recognitionRequest.results ?? []).compactMap { $0.topCandidates(1).first?.string }.joined(separator: " ")
    let normalizedRenderedText = renderedText.lowercased().filter { $0.isLetter || $0.isNumber }
    let missingMarkers = expectedMarkers.filter { !normalizedRenderedText.contains($0) }
    guard missingMarkers.isEmpty else {
        fputs("\(screenshotName) does not show its expected page content: \(missingMarkers.joined(separator: ", ")).\n", stderr)
        fputs("Recognized: \(renderedText)\n", stderr)
        exit(1)
    }
    print("Verified rendered content: \(screenshotName)")
} catch {
    fputs("Cannot inspect \(screenshotName): \(error.localizedDescription)\n", stderr)
    exit(1)
}
