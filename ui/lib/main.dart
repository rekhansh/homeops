import 'package:material_ui/material_ui.dart';

import 'core/nodes/node_manager.dart';
import 'features/onboarding/onboarding_screen.dart';
import 'features/shell/app_shell.dart';
import 'theme/theme_engine.dart';

void main() {
  runApp(const HomeopsApp());
}

class HomeopsApp extends StatefulWidget {
  const HomeopsApp({super.key});

  @override
  State<HomeopsApp> createState() => _HomeopsAppState();
}

class _HomeopsAppState extends State<HomeopsApp> {
  final NodeManager _nodes = NodeManager();
  final ThemeEngine _themeEngine = ThemeEngine();

  @override
  void initState() {
    super.initState();
    _nodes.refreshAll();
  }

  @override
  void dispose() {
    _nodes.dispose();
    _themeEngine.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: Listenable.merge([_nodes, _themeEngine]),
      builder: (context, _) {
        final initialized = _nodes.status?.initialized ?? false;
        final ready = initialized && _nodes.isAuthenticated;

        return MaterialApp(
          title: 'HomeOps',
          debugShowCheckedModeBanner: false,
          theme: _themeEngine.themeData,
          home: ready
              ? AppShell(nodes: _nodes, themeEngine: _themeEngine)
              : OnboardingScreen(nodes: _nodes),
        );
      },
    );
  }
}
