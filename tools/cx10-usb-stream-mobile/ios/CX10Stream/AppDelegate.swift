import UIKit

/// 不使用 SceneDelegate / storyboard，AppDelegate 直接建立 window，
/// 減少手寫 project 時的設定面（Info.plist 不需要 scene manifest）。
@main
final class AppDelegate: UIResponder, UIApplicationDelegate {

    var window: UIWindow?

    func application(_ application: UIApplication,
                     didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]?) -> Bool {
        let window = UIWindow(frame: UIScreen.main.bounds)
        window.rootViewController = ViewController()
        window.backgroundColor = .black
        self.window = window
        window.makeKeyAndVisible()
        return true
    }

    func application(_ application: UIApplication,
                     supportedInterfaceOrientationsFor window: UIWindow?) -> UIInterfaceOrientationMask {
        return .landscape
    }

    func applicationWillResignActive(_ application: UIApplication) {
        // 進背景時解碼資源可能被系統收回；回前景後 renderer 會偵測
        // requiresFlushToResumeDecoding / status failed 並等下一個 IDR。
        // 這裡不主動斷線，避免短暫切換 app 就要重新等 viewer 釋放。
    }
}
