import 'package:flutter/material.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/shell/shell_header.dart';
import 'package:solvix/shared/soft_card.dart';

const AppTokens _tokens = AppTokens.light;

/// Holds the place of the what-if simulator until it exists. It shows no
/// scenarios and no numbers.
class SimulateScreen extends StatelessWidget {
  const SimulateScreen({required this.business, super.key});

  final Business business;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return ListView(
      padding: EdgeInsets.all(spacing.s2),
      children: [
        ShellHeader(business: business),
        SoftCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'Simulate is coming',
                style: Theme.of(context).textTheme.titleLarge
                    ?.copyWith(fontWeight: FontWeight.w900),
              ),
              SizedBox(height: spacing.s1),
              Text(
                'Here you will try what-ifs, such as a new hire or a late '
                'payment, on a copy of your forecast. Nothing you try will '
                'change your real records.',
                style: TextStyle(
                  color: _tokens.slate,
                  fontSize: 16,
                  height: 1.5,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}
