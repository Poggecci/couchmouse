import 'dart:js_interop';

@JS('URL')
extension type _BrowserUrl._(JSObject _) implements JSObject {
  external _BrowserUrl(JSString input);

  external JSString get href;
}

Uri? parseBrowserAddress(String address) {
  try {
    // Match the browser's IPv4 normalization, including forms like 127.1.
    return Uri.tryParse(_BrowserUrl(address.toJS).href.toDart);
  } catch (_) {
    return null;
  }
}

@JS('location.assign')
external void _assign(JSString address);

void openCheeseBoard(Uri address) => _assign(address.toString().toJS);
