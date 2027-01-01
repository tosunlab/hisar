import SwiftUI

struct PasswordGeneratorSheet: View {
    var use: (String) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var password = ""

    var body: some View {
        NavigationStack {
            PasswordGeneratorView(password: $password)
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button {
                            dismiss()
                        } label: {
                            Label("Close", systemImage: "xmark")
                        }
                    }
                    ToolbarItem(placement: .confirmationAction) {
                        Button("Use") {
                            use(password)
                            dismiss()
                        }
                        .disabled(password.isEmpty)
                        .accessibilityIdentifier("generator-use")
                    }
                }
        }
        .presentationDetents([.medium, .large])
    }
}

/// GeneratorKind is what the generator makes: a password of random characters or a passphrase of random words.
enum GeneratorKind: String, CaseIterable, Identifiable {
    case password
    case passphrase

    var id: String { rawValue }

    var label: String {
        switch self {
        case .password: "Password"
        case .passphrase: "Passphrase"
        }
    }
}

struct PasswordGeneratorView: View {
    @Binding var password: String

    @EnvironmentObject private var model: AppModel
    @State private var kind = GeneratorKind.password
    @State private var length = 24.0
    @State private var isDigitIncluded = true
    @State private var isSymbolIncluded = true
    @State private var wordCount = 5.0
    @State private var separator = PassphraseSeparator.hyphen
    @State private var isCapitalized = false
    @State private var isNumberIncluded = false
    @State private var entropyBits = 0.0

    var body: some View {
        Form {
            Section {
                Picker("Generate", selection: $kind) {
                    ForEach(GeneratorKind.allCases) { kind in
                        Text(kind.label).tag(kind)
                    }
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                .accessibilityIdentifier("generator-kind")
                Text(password.isEmpty ? " " : password)
                    .font(.title3.monospaced().weight(.medium))
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                    .contentTransition(.opacity)
                    .accessibilityIdentifier("generated-password")
                ItemPasswordStrengthMeter(password: password)
                if kind == .passphrase, entropyBits > 0 {
                    Text("\(Int(entropyBits)) bits of entropy")
                        .font(.footnote)
                        .foregroundStyle(.themeSecondary)
                        .accessibilityIdentifier("generated-entropy")
                }
                Button {
                    Task { await generate() }
                } label: {
                    Label("Regenerate", systemImage: "arrow.clockwise")
                }
                .accessibilityIdentifier("generator-regenerate")
                Button {
                    model.copyText(password, label: kind.label)
                } label: {
                    Label("Copy", systemImage: "doc.on.doc")
                }
                .disabled(password.isEmpty)
                .accessibilityIdentifier("generator-copy")
            }
            Section {
                switch kind {
                case .password:
                    countSlider("Length", value: $length, range: 8...64, identifier: "generator-length")
                    Toggle("Digits", isOn: $isDigitIncluded)
                    Toggle("Symbols", isOn: $isSymbolIncluded)
                case .passphrase:
                    countSlider("Words", value: $wordCount, range: 3...20, identifier: "generator-words")
                    Picker("Separator", selection: $separator) {
                        ForEach(PassphraseSeparator.allCases) { separator in
                            Text(separator.label).tag(separator)
                        }
                    }
                    .accessibilityIdentifier("generator-separator")
                    Toggle("Capitalize", isOn: $isCapitalized)
                        .accessibilityIdentifier("generator-capitalize")
                    Toggle("Number", isOn: $isNumberIncluded)
                        .accessibilityIdentifier("generator-number")
                }
            } header: {
                Text("Options")
                    .foregroundStyle(.themeSecondary)
            }
        }
        .navigationTitle("Password generator")
        .task { await generate() }
        .onChange(of: kind) { _, _ in Task { await generate() } }
        .onChange(of: length) { _, _ in Task { await generate() } }
        .onChange(of: isDigitIncluded) { _, _ in Task { await generate() } }
        .onChange(of: isSymbolIncluded) { _, _ in Task { await generate() } }
        .onChange(of: wordCount) { _, _ in Task { await generate() } }
        .onChange(of: separator) { _, _ in Task { await generate() } }
        .onChange(of: isCapitalized) { _, _ in Task { await generate() } }
        .onChange(of: isNumberIncluded) { _, _ in Task { await generate() } }
    }

    private func countSlider(_ title: String, value: Binding<Double>, range: ClosedRange<Double>, identifier: String) -> some View {
        HStack(spacing: 12) {
            Text(title)
                .accessibilityHidden(true)
            Slider(value: value, in: range, step: 1) {
                Text(title)
            }
            // A slider reads its value as a percentage by default; the value is a count.
            .accessibilityValue("\(Int(value.wrappedValue))")
            .accessibilityIdentifier(identifier)
            // Two digits' width, so the slider keeps its length when the value drops below 10.
            Text(verbatim: "00")
                .monospacedDigit()
                .hidden()
                .overlay(alignment: .trailing) {
                    Text("\(Int(value.wrappedValue))")
                        .monospacedDigit()
                }
                .accessibilityHidden(true)
        }
    }

    private func generate() async {
        switch kind {
        case .password:
            if let generatedPassword = await model.generatePassword(length: Int(length), isDigitIncluded: isDigitIncluded, isSymbolIncluded: isSymbolIncluded) {
                password = generatedPassword
            }
        case .passphrase:
            if let generated = await model.generatePassphrase(wordCount: Int(wordCount), separator: separator, isCapitalized: isCapitalized, isNumberIncluded: isNumberIncluded) {
                password = generated.passphrase
                entropyBits = generated.entropyBits
            }
        }
    }
}

struct StandalonePasswordGeneratorView: View {
    @State private var password = ""

    var body: some View {
        PasswordGeneratorView(password: $password)
    }
}
