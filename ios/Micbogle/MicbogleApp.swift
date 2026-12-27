import SwiftUI

@main
struct MicbogleApp: App {
    var body: some Scene {
        WindowGroup { ContentView() }
    }
}

struct ContentView: View {
    @StateObject private var model = Model()
    @Environment(\.scenePhase) private var phase
    @FocusState private var typing: Bool

    var body: some View {
        let idle = model.status == nil
        VStack(spacing: 16) {
            Text(model.text)
                .font(.title3)
                .multilineTextAlignment(.center)
                .frame(minHeight: 60)
                .padding(.bottom, 16)
                .accessibilityIdentifier("status")

            TextField("PC address", text: $model.address)
                .textFieldStyle(.roundedBorder)
                .multilineTextAlignment(.center)
                .keyboardType(.URL)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .submitLabel(.done)
                .focused($typing)
                .opacity(idle ? 1 : 0)
                .disabled(!idle)
                .accessibilityIdentifier("address")

            Button {
                typing = false
                if idle { model.connect() } else { model.disconnect() }
            } label: {
                Text(idle ? "Connect" : "Disconnect")
                    .font(.headline)
                    .frame(maxWidth: .infinity, minHeight: 44)
            }
            .buttonStyle(.borderedProminent)
            .accessibilityIdentifier("button")

            Button {
                typing = false
                model.openPad()
            } label: {
                Text("mGBA")
                    .font(.headline)
                    .frame(maxWidth: .infinity, minHeight: 44)
            }
            .buttonStyle(.borderless)
            .accessibilityIdentifier("padButton")
        }
        .padding(32)
        .frame(maxWidth: 480)
        .onAppear { model.setVisible(phase != .background) }
        .onChange(of: phase) { model.setVisible($0 != .background) }
    }
}
