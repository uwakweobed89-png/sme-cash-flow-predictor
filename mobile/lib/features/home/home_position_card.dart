import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/home/cash_position_card.dart';
import 'package:solvix/features/home/home_models.dart';
import 'package:solvix/features/home/home_providers.dart';
import 'package:solvix/shared/async_view.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;

/// The headline card of Home: the latest balance, whether it is above the
/// reserve, the reserve itself and the room between the two.
class HomePositionCard extends ConsumerWidget {
  const HomePositionCard({required this.business, super.key});

  final Business business;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final position = ref.watch(cashPositionProvider(business.id));
    final spacing = _tokens.spacing;
    return position.maybeWhen(
      data: (data) => data.isEmpty
          ? SoftCard(
              padding: EdgeInsets.all(spacing.s2),
              child: const EmptyCashPosition(),
            )
          : _PositionBody(
              balanceKobo: data.points.last.balanceKobo,
              reserveKobo: business.operatingReserveKobo,
            ),
      orElse: () => SoftCard(
        padding: EdgeInsets.all(spacing.s2),
        child: AsyncView<CashPosition>(
          value: position,
          onRetry: () => ref.invalidate(cashPositionProvider(business.id)),
          ready: (_) => const SizedBox.shrink(),
        ),
      ),
    );
  }
}

class _PositionBody extends StatelessWidget {
  const _PositionBody({required this.balanceKobo, required this.reserveKobo});

  final int balanceKobo;
  final int reserveKobo;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final bufferKobo = balanceKobo - reserveKobo;
    final safe = bufferKobo >= 0;
    final bufferColor = safe ? _tokens.emerald : _tokens.alertText;
    return SoftCard(
      fill: safe ? _tokens.mintTint : _tokens.pinkTint,
      padding: EdgeInsets.all(spacing.s2),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  'CASH POSITION',
                  style: TextStyle(
                    color: _tokens.slate,
                    fontSize: _tokens.type.caption,
                    fontWeight: FontWeight.w800,
                    letterSpacing: 0.8,
                  ),
                ),
              ),
              ToneChip(
                label: safe ? 'Safe reserve' : 'Below reserve',
                tone: safe ? ChipTone.green : ChipTone.red,
                icon: safe
                    ? Icons.check_circle_outline
                    : Icons.warning_amber_rounded,
              ),
            ],
          ),
          SizedBox(height: spacing.s1),
          FittedBox(
            fit: BoxFit.scaleDown,
            alignment: Alignment.centerLeft,
            child: Text(
              formatNaira(balanceKobo),
              key: const Key('home-balance'),
              style: TextStyle(
                fontFamily: _tokens.type.figureFamily,
                fontSize: _tokens.type.balance,
                fontWeight: FontWeight.w800,
                color: _tokens.ink,
              ),
            ),
          ),
          SizedBox(height: spacing.s2),
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(
                child: _Figure(
                  label: 'Reserve floor',
                  value: formatNaira(reserveKobo),
                  color: _tokens.ink,
                ),
              ),
              SizedBox(width: spacing.s1),
              Expanded(
                child: _Figure(
                  label: 'Room above reserve',
                  value: formatNairaSigned(bufferKobo),
                  color: bufferColor,
                  end: true,
                  valueKey: const Key('home-buffer'),
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _Figure extends StatelessWidget {
  const _Figure({
    required this.label,
    required this.value,
    required this.color,
    this.end = false,
    this.valueKey,
  });

  final String label;
  final String value;
  final Color color;
  final bool end;
  final Key? valueKey;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: end
          ? CrossAxisAlignment.end
          : CrossAxisAlignment.start,
      children: [
        Text(
          label,
          style: TextStyle(
            color: _tokens.slate,
            fontSize: _tokens.type.bodySmall,
            fontWeight: FontWeight.w600,
          ),
        ),
        FittedBox(
          fit: BoxFit.scaleDown,
          alignment: end ? Alignment.centerRight : Alignment.centerLeft,
          child: Text(
            value,
            key: valueKey,
            style: TextStyle(
              fontFamily: _tokens.type.figureFamily,
              fontSize: _tokens.type.body,
              fontWeight: FontWeight.w800,
              color: color,
            ),
          ),
        ),
      ],
    );
  }
}
