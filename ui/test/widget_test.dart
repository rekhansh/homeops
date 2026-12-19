import 'package:flutter_test/flutter_test.dart';

import 'package:homeops_ui/main.dart';

void main() {
  testWidgets('HomeopsApp boots into onboarding without throwing', (WidgetTester tester) async {
    await tester.pumpWidget(const HomeopsApp());
    expect(find.text('Welcome to HomeOps'), findsOneWidget);
  });
}
