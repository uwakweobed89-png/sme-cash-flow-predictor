import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/charts/accuracy_models.dart';
import 'package:solvix/features/forecast/experimental_badge.dart';
import 'package:solvix/shared/async_view.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;
const int _basisPointsPerPercent = 100;

/// Plain names for the model ids the server sends. An id the app does not
/// know is shown as the server sent it.
const Map<String, String> _modelNames = <String, String>{
  'baseline-weekday-median-v2': 'Our forecast',
  'naive-same-weekday-v1': 'Same weekday last week',
  'benchmark-zero-v1': 'Assume no cash movement',
  'benchmark-trailing-mean-v1': 'Recent daily average',
};

/// How the forecast would have done on this business's own past data,
/// measured against simple guesses. It is a backtest, never a promise.
class AccuracyPanel extends ConsumerWidget {
  const AccuracyPanel({required this.business, super.key});

  final Business business;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final report = ref.watch(accuracyProvider(business.id));
    final spacing = _tokens.spacing;
    return SoftCard(
      padding: EdgeInsets.all(spacing.s2),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'Forecast accuracy',
            style: TextStyle(
              fontWeight: FontWeight.w800,
              fontSize: _tokens.type.body,
            ),
          ),
          SizedBox(height: spacing.s1),
          const ExperimentalBadge(),
          SizedBox(height: spacing.s2),
          AsyncView<AccuracyReport>(
            value: report,
            onRetry: () => ref.invalidate(accuracyProvider(business.id)),
            ready: (data) => switch (data.state) {
              'ok' => _Scores(report: data),
              'empty' => const _Message(
                'No transactions yet, so there is nothing to score.',
              ),
              _ => const _Message(
                'There is not enough history yet to score the forecast. It '
                'needs more days of transactions.',
              ),
            },
          ),
        ],
      ),
    );
  }
}

class _Message extends StatelessWidget {
  const _Message(this.text);

  final String text;

  @override
  Widget build(BuildContext context) {
    return Text(
      text,
      key: const Key('accuracy-message'),
      style: TextStyle(color: _tokens.slate, fontSize: _tokens.type.body),
    );
  }
}

class _Scores extends StatelessWidget {
  const _Scores({required this.report});

  final AccuracyReport report;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final beats = report.baselineBeatsZero;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        ToneChip(
          key: const Key('accuracy-verdict'),
          label: beats
              ? 'Better than assuming no cash movement'
              : 'Not better than assuming no cash movement',
          tone: beats ? ChipTone.green : ChipTone.amber,
          icon: beats ? Icons.check_circle_outline : Icons.info_outline,
        ),
        SizedBox(height: spacing.s1),
        Text(
          'Tested on ${report.origins} past start dates from this business.',
          style: TextStyle(
            color: _tokens.slate,
            fontSize: _tokens.type.bodySmall,
          ),
        ),
        SizedBox(height: spacing.s2),
        for (final model in report.models) ...[
          _ModelRow(model: model),
          SizedBox(height: spacing.s1),
        ],
        SizedBox(height: spacing.s1),
        Text(
          report.note,
          style: TextStyle(
            color: _tokens.slateLight,
            fontSize: _tokens.type.caption,
          ),
        ),
      ],
    );
  }
}

class _ModelRow extends StatelessWidget {
  const _ModelRow({required this.model});

  final ModelScore model;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final coverage = model.horizons.isEmpty
        ? null
        : model.horizons.fold<int>(0, (sum, item) => sum + item.coverageBps) ~/
              model.horizons.length ~/
              _basisPointsPerPercent;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: _tokens.paper,
        borderRadius: BorderRadius.circular(_tokens.radiusCard),
        border: Border.all(color: _tokens.hairlineBorder),
      ),
      child: Padding(
        padding: EdgeInsets.all(spacing.s2),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              _modelNames[model.model] ?? model.model,
              style: const TextStyle(fontWeight: FontWeight.w800),
            ),
            SizedBox(height: spacing.hairline),
            Text(
              'Typical running-total miss ${formatNaira(model.overallErrorKobo)}',
              style: TextStyle(
                color: _tokens.slate,
                fontSize: _tokens.type.bodySmall,
              ),
            ),
            if (model.hasBand && coverage != null)
              Text(
                'The likely range held the real balance about $coverage% '
                'of the time',
                style: TextStyle(
                  color: _tokens.slate,
                  fontSize: _tokens.type.bodySmall,
                ),
              ),
          ],
        ),
      ),
    );
  }
}
