import Foundation

/// LinkOpening says where a link opened in the app goes: a web page opens in
/// the app's own browser, which comes up from the bottom, and everything the
/// system or another app does better opens there.
public enum LinkOpening {
    public enum Way: Equatable, Sendable {
        /// The in-app browser, over whatever is on screen.
        case inApp
        /// The app of the site when it is installed, and the in-app browser
        /// when it is not.
        case siteApp
        /// The system: another app, or Safari itself.
        case system
    }

    /// Hosts whose pages belong to an app of the system. Directions, and a
    /// place shared from Maps, open the Maps app, and an app's page opens
    /// the App Store.
    private static let systemHosts: Set<String> = ["maps.apple.com", "maps.apple", "apps.apple.com"]

    /// Where this app's own universal links are: teanode.com/app/*, which iOS
    /// opens in the app when it is installed.
    private static let appPathPrefix = "/app"

    /// Whether a link is a GitHub pull request or issue, or a page within one.
    private static func isGitHubPullRequestOrIssue(host: String, path: String) -> Bool {
        guard host == "github.com" || host == "www.github.com" else { return false }
        let segments = path.split(separator: "/")
        guard segments.count >= 4, ["pull", "issues"].contains(segments[2].lowercased()) else { return false }
        return segments[3].allSatisfy { $0.isASCII && $0.isNumber }
    }

    /// How a link opens. Only an http or https link opens in the app's
    /// browser; mailto:, tel:, sms:, teanode:// and any other scheme is the
    /// system's, and so are the web pages that something else handles:
    /// Apple Maps, this app's own universal links, and a configuration
    /// profile, which only Safari installs. A GitHub pull request or issue is
    /// GitHub's app's, for whoever has it.
    public static func way(for link: URL) -> Way {
        guard let scheme = link.scheme?.lowercased(), scheme == "http" || scheme == "https",
            let host = link.host?.lowercased(), !host.isEmpty
        else { return .system }
        if systemHosts.contains(host) { return .system }
        if host == ConnectLink.host, link.path == appPathPrefix || link.path.hasPrefix(appPathPrefix + "/") { return .system }
        if link.path.lowercased().hasSuffix(".mobileconfig") { return .system }
        if isGitHubPullRequestOrIssue(host: host, path: link.path) { return .siteApp }
        return .inApp
    }
}
