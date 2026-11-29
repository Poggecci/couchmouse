Uri? parseBrowserAddress(String address) => Uri.tryParse(address);

String? takePairingCode() => null;

void openCheeseBoard(Uri address) {
  throw UnsupportedError('The Pages preview runs in a web browser.');
}
