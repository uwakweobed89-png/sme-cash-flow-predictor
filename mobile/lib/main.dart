import 'package:flutter/material.dart';

void main() {
  runApp(const SolvixApp());
}

/// Placeholder shell; the real app shell arrives in a later M6 task.
class SolvixApp extends StatelessWidget {
  const SolvixApp({super.key});

  @override
  Widget build(BuildContext context) {
    return const MaterialApp(
      title: 'Solvix',
      home: Scaffold(body: Center(child: Text('Solvix'))),
    );
  }
}
