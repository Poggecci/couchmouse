import 'dart:js_interop';

@JS('location.assign')
external void _assign(JSString address);

void openCheeseBoard(Uri address) => _assign(address.toString().toJS);
