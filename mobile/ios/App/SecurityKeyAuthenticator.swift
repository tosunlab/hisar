import AuthenticationServices
import CryptoKit
import Foundation
import HisarKit
import UIKit

/// SecurityKeyAuthenticator runs HisarKit's security key ceremonies with AuthenticationServices' security key provider and
/// the PRF extension (iOS 26.4 and later): NFC, USB-C and Lightning keys, with iOS's own sheet, touch and PIN prompts.
/// The relying party must be one of the app's associated domains (webcredentials:tryhisar.com).
final class SecurityKeyAuthenticator: NSObject, HisarkitSecurityKeyAuthenticatorProtocol {
    /// relyingPartyID is HisarSecurityKeyDomain from Info.plist (tryhisar.com); empty in a build without the associated
    /// domain, such as the personal team's, which then offers no security keys.
    static let relyingPartyID = Bundle.main.object(forInfoDictionaryKey: "HisarSecurityKeyDomain") as? String ?? ""

    private let lock = NSLock()
    private var controller: ASAuthorizationController?
    private var delegate: CeremonyDelegate?

    func isAvailable() -> Bool {
        guard !Self.relyingPartyID.isEmpty else { return false }
        if #available(iOS 26.4, *) { return true }
        return false
    }

    func getRelyingPartyID() -> String { Self.relyingPartyID }

    func cancel() {
        let controller = lock.withLock { self.controller }
        DispatchQueue.main.async { controller?.cancel() }
    }

    func createCredential(_ requestJSON: String?, error: NSErrorPointer) -> String {
        do {
            guard #available(iOS 26.4, *) else { throw SecurityKeyError.unsupported }
            let request = try JSONDecoder().decode(CreationRequest.self, from: Data((requestJSON ?? "").utf8))
            let provider = ASAuthorizationSecurityKeyPublicKeyCredentialProvider(relyingPartyIdentifier: request.rpId)
            let registration = provider.createCredentialRegistrationRequest(
                challenge: Self.makeChallenge(), displayName: request.userName, name: request.userName, userID: request.userId)
            registration.credentialParameters = [ASAuthorizationPublicKeyCredentialParameters(algorithm: .ES256)]
            registration.excludedCredentials = (request.excludeCredentialIds ?? []).map {
                ASAuthorizationSecurityKeyPublicKeyCredentialDescriptor(credentialID: $0, transports: ASAuthorizationSecurityKeyPublicKeyCredentialDescriptor.Transport.allSupported)
            }
            registration.residentKeyPreference = .discouraged
            registration.userVerificationPreference = .preferred
            registration.prf = .inputValues(.saltInput1(request.prfSalt))
            let authorization = try perform(registration)
            guard let credential = authorization.credential as? ASAuthorizationSecurityKeyPublicKeyCredentialRegistration,
                  let attestationObject = credential.rawAttestationObject else {
                throw SecurityKeyError.message("The security key did not create a credential.")
            }
            if let prf = credential.prf, !prf.isSupported { throw SecurityKeyError.unsupported }
            let answer = CreationAnswer(credentialId: credential.credentialID, attestationObject: attestationObject, prfOutput: credential.prf?.first.map(Self.readKey))
            return String(decoding: try JSONEncoder().encode(answer), as: UTF8.self)
        } catch let caught {
            error?.pointee = Self.convert(caught)
            return ""
        }
    }

    func getAssertion(_ requestJSON: String?, error: NSErrorPointer) -> String {
        do {
            guard #available(iOS 26.4, *) else { throw SecurityKeyError.unsupported }
            let request = try JSONDecoder().decode(AssertionRequest.self, from: Data((requestJSON ?? "").utf8))
            let provider = ASAuthorizationSecurityKeyPublicKeyCredentialProvider(relyingPartyIdentifier: request.rpId)
            // An approval signs HisarKit's challenge, which names the request (docs/docs/security/accounts.md#approving-with-a-security-key); an unlock signs a random one.
            let assertionRequest = provider.createCredentialAssertionRequest(challenge: request.challenge ?? Self.makeChallenge())
            assertionRequest.allowedCredentials = request.credentials.map {
                ASAuthorizationSecurityKeyPublicKeyCredentialDescriptor(credentialID: $0.credentialId, transports: ASAuthorizationSecurityKeyPublicKeyCredentialDescriptor.Transport.allSupported)
            }
            assertionRequest.userVerificationPreference = Self.chooseUserVerification(request.credentials.map(\.userVerificationRequired))
            var saltByCredential: [Data: ASAuthorizationPublicKeyCredentialPRFAssertionInput.InputValues] = [:]
            for credential in request.credentials {
                if let prfSalt = credential.prfSalt {
                    saltByCredential[credential.credentialId] = .saltInput1(prfSalt)
                }
            }
            if !saltByCredential.isEmpty {
                assertionRequest.prf = .perCredentialInputValues(saltByCredential)
            }
            let authorization = try perform(assertionRequest)
            guard let assertion = authorization.credential as? ASAuthorizationSecurityKeyPublicKeyCredentialAssertion else {
                throw SecurityKeyError.message("The security key did not answer.")
            }
            let output = assertion.prf?.first
            if !saltByCredential.isEmpty && output == nil { throw SecurityKeyError.unsupported }
            let isApproval = request.challenge != nil
            let answer = AssertionAnswer(
                credentialId: assertion.credentialID, authenticatorData: assertion.rawAuthenticatorData ?? Data(), prfOutput: output.map(Self.readKey),
                clientDataJSON: isApproval ? assertion.rawClientDataJSON : nil, signature: isApproval ? assertion.signature : nil)
            return String(decoding: try JSONEncoder().encode(answer), as: UTF8.self)
        } catch let caught {
            error?.pointee = Self.convert(caught)
            return ""
        }
    }

    /// chooseUserVerification asks for the PIN when every credential was added with it, never when none was, and lets
    /// the key decide otherwise: a key with a PIN then checks it. Core refuses an answer without the PIN where one is needed.
    static func chooseUserVerification(_ allRequired: [Bool]) -> ASAuthorizationPublicKeyCredentialUserVerificationPreference {
        if !allRequired.isEmpty && allRequired.allSatisfy({ $0 }) { return .required }
        if !allRequired.contains(true) { return .discouraged }
        return .preferred
    }

    /// perform runs one request on the main thread and waits for it on the calling (Go) thread.
    private func perform(_ request: ASAuthorizationRequest) throws -> ASAuthorization {
        let semaphore = DispatchSemaphore(value: 0)
        let delegate = CeremonyDelegate { semaphore.signal() }
        DispatchQueue.main.async {
            let controller = ASAuthorizationController(authorizationRequests: [request])
            controller.delegate = delegate
            controller.presentationContextProvider = delegate
            self.lock.withLock {
                self.controller = controller
                self.delegate = delegate
            }
            controller.performRequests()
        }
        semaphore.wait()
        lock.withLock {
            controller = nil
            self.delegate = nil
        }
        return try delegate.result.get()
    }

    private static func makeChallenge() -> Data {
        Data((0..<32).map { _ in UInt8.random(in: .min ... .max) })
    }

    private static func readKey(_ key: SymmetricKey) -> Data {
        key.withUnsafeBytes { Data($0) }
    }

    /// convert gives HisarKit the codes it turns into core's errors (hisarkit/securitykey.go).
    static func convert(_ error: Error) -> NSError {
        let message: String
        switch error {
        case let error as SecurityKeyError:
            message = error.codedMessage
        case let error as ASAuthorizationError where error.code == .canceled:
            message = "cancelled: The security key check was cancelled."
        case let error as ASAuthorizationError where error.code == .matchedExcludedCredential:
            message = "already-added: This security key is already added."
        case let error as ASAuthorizationError where error.code == .notHandled || error.code == .notInteractive:
            message = "The security key check could not start. Try again."
        default:
            message = (error as NSError).localizedDescription
        }
        return NSError(domain: "com.tryhisar.hisar.security-key", code: 1, userInfo: [NSLocalizedDescriptionKey: message])
    }
}

enum SecurityKeyError: Error {
    case unsupported
    case message(String)

    var codedMessage: String {
        switch self {
        case .unsupported: return "unsupported: This security key cannot unlock Hisar: it does not support the PRF extension."
        case .message(let message): return message
        }
    }
}

private struct CreationRequest: Decodable {
    var rpId: String
    var userId: Data
    var userName: String
    var excludeCredentialIds: [Data]?
    var prfSalt: Data
}

private struct CreationAnswer: Encodable {
    var credentialId: Data
    var attestationObject: Data
    var prfOutput: Data?
}

private struct AssertionRequest: Decodable {
    struct Credential: Decodable {
        var credentialId: Data
        /// prfSalt is absent for an approval, which needs only the signature.
        var prfSalt: Data?
        var userVerificationRequired: Bool
    }

    var rpId: String
    var credentials: [Credential]
    /// challenge is an approval's, which the key signs; an unlock has none.
    var challenge: Data?
}

private struct AssertionAnswer: Encodable {
    var credentialId: Data
    var authenticatorData: Data
    var prfOutput: Data?
    var clientDataJSON: Data?
    var signature: Data?
}

/// CeremonyDelegate keeps one ceremony's answer and presents iOS's sheet over the key window.
private final class CeremonyDelegate: NSObject, ASAuthorizationControllerDelegate, ASAuthorizationControllerPresentationContextProviding {
    private let onFinish: () -> Void
    private(set) var result: Result<ASAuthorization, Error> = .failure(SecurityKeyError.message("The security key did not answer."))

    init(onFinish: @escaping () -> Void) {
        self.onFinish = onFinish
    }

    func authorizationController(controller: ASAuthorizationController, didCompleteWithAuthorization authorization: ASAuthorization) {
        result = .success(authorization)
        onFinish()
    }

    func authorizationController(controller: ASAuthorizationController, didCompleteWithError error: Error) {
        result = .failure(error)
        onFinish()
    }

    func presentationAnchor(for controller: ASAuthorizationController) -> ASPresentationAnchor {
        let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
        if let keyWindow = scenes.flatMap(\.windows).first(where: \.isKeyWindow) { return keyWindow }
        guard let scene = scenes.first else { preconditionFailure("Hisar presents a security key sheet without a window scene") }
        return scene.windows.first ?? UIWindow(windowScene: scene)
    }
}
