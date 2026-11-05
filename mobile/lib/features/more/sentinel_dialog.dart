import 'package:flutter/material.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/shared/app_switch.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;
const List<int> _quickNaira = <int>[10000, 15000, 20000, 25000, 35000, 50000];
const List<int> _leadDays = <int>[7, 14, 30, 60];
const int _maxThresholdNaira = 100000;
const int _thresholdStepNaira = 1000;
const int _defaultLeadDays = 30;
const double _headerIcon = 48;
const String savedMessage =
    'Kept for this visit only. Push alerts are not active yet, so nothing '
    'will be sent.';

/// Opens the Push Sentinel settings as a dialog: a yellow header, three tabs
/// and a Cancel and Save footer, as in the prototype. Push delivery is not in
/// the app yet, so the choices are kept for the visit only and the dialog
/// says so.
Future<void> showSentinelDialog(BuildContext context, Business business) {
  return showDialog<void>(
    context: context,
    builder: (dialogContext) => _SentinelDialog(business: business),
  );
}

enum _Tab {
  settings('Settings', Icons.bolt),
  preview('Lockscreen Preview', Icons.smartphone),
  history('History', Icons.history);

  const _Tab(this.label, this.icon);

  final String label;
  final IconData icon;
}

class _SentinelDialog extends StatefulWidget {
  const _SentinelDialog({required this.business});

  final Business business;

  @override
  State<_SentinelDialog> createState() => _SentinelDialogState();
}

class _SentinelDialogState extends State<_SentinelDialog> {
  _Tab _tab = _Tab.settings;
  bool _alertsOn = true;
  bool _whenMinimized = true;
  bool _critical = true;
  bool _warning = true;
  bool _chime = true;
  bool _haptic = true;
  int _leadTime = _defaultLeadDays;
  late int _thresholdNaira = (widget.business.operatingReserveKobo ~/ 100)
      .clamp(0, _maxThresholdNaira);

  void _save() {
    Navigator.of(context).pop();
    ScaffoldMessenger.maybeOf(context)
        ?.showSnackBar(const SnackBar(content: Text(savedMessage)));
  }

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Dialog(
      backgroundColor: _tokens.card,
      insetPadding: EdgeInsets.all(spacing.s2),
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(spacing.s3),
        side: BorderSide(color: _tokens.ink, width: _tokens.outline),
      ),
      clipBehavior: Clip.antiAlias,
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxHeight: MediaQuery.sizeOf(context).height * 0.85,
          maxWidth: 480,
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _Header(onClose: () => Navigator.of(context).pop()),
            _TabBar(
              selected: _tab,
              onSelected: (tab) => setState(() => _tab = tab),
            ),
            Flexible(
              child: ColoredBox(
                color: _tokens.paper,
                child: SingleChildScrollView(
                  padding: EdgeInsets.all(spacing.s2),
                  child: switch (_tab) {
                    _Tab.settings => _settings(),
                    _Tab.preview => _Preview(
                      thresholdNaira: _thresholdNaira,
                      leadTime: _leadTime,
                    ),
                    _Tab.history => const _History(),
                  },
                ),
              ),
            ),
            _Footer(onCancel: () => Navigator.of(context).pop(), onSave: _save),
          ],
        ),
      ),
    );
  }

  Widget _settings() {
    final spacing = _tokens.spacing;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _Panel(
          fill: _tokens.pinkTint,
          child: Row(
            children: [
              Icon(Icons.notifications_off_outlined, color: _tokens.alertText),
              SizedBox(width: spacing.s1),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    const Text(
                      'Push permission: not available yet',
                      style: TextStyle(fontWeight: FontWeight.w900),
                    ),
                    Text(
                      'This app cannot send push alerts yet. Open alerts show '
                      'on Home and in the Alerts tab.',
                      style: TextStyle(
                        color: _tokens.slate,
                        fontSize: _tokens.type.bodySmall,
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
        SizedBox(height: spacing.s1),
        _SwitchPanel(
          title: 'Danger Zone Push Alerts',
          body:
              'Trigger instant push notification when cash falls below '
              'threshold',
          value: _alertsOn,
          onChanged: (value) => setState(() => _alertsOn = value),
        ),
        SizedBox(height: spacing.s1),
        _SwitchPanel(
          title: 'Notify When App is Minimized',
          badge: const ToneChip(
            label: 'Priority Sentinel',
            tone: ChipTone.purple,
          ),
          body:
              'Keeps monitoring cash flow gaps in the background and '
              'alerts you even when the app is minimized.',
          value: _whenMinimized,
          onChanged: (value) => setState(() => _whenMinimized = value),
        ),
        SizedBox(height: spacing.s1),
        _Panel(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  const Expanded(
                    child: Text(
                      'Custom Breach Trigger Threshold',
                      style: TextStyle(fontWeight: FontWeight.w900),
                    ),
                  ),
                  ToneChip(
                    key: const Key('sentinel-threshold'),
                    label: formatNaira(_thresholdNaira * 100),
                    tone: ChipTone.red,
                  ),
                ],
              ),
              Text(
                'Send push notification whenever projected balance dips '
                'below:',
                style: TextStyle(
                  color: _tokens.slate,
                  fontSize: _tokens.type.bodySmall,
                ),
              ),
              Slider(
                key: const Key('sentinel-slider'),
                value: _thresholdNaira.toDouble(),
                max: _maxThresholdNaira.toDouble(),
                divisions: _maxThresholdNaira ~/ _thresholdStepNaira,
                activeColor: _tokens.alert,
                onChanged: (value) =>
                    setState(() => _thresholdNaira = value.round()),
              ),
              Wrap(
                spacing: spacing.s1,
                runSpacing: spacing.s1,
                children: [
                  for (final naira in _quickNaira)
                    _Choice(
                      label: formatNairaCompact(naira * 100),
                      selected: _thresholdNaira == naira,
                      onTap: () => setState(() => _thresholdNaira = naira),
                    ),
                ],
              ),
            ],
          ),
        ),
        SizedBox(height: spacing.s1),
        _Panel(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  const Expanded(
                    child: Text(
                      'Notification Lead Time Window',
                      style: TextStyle(fontWeight: FontWeight.w900),
                    ),
                  ),
                  Text(
                    '$_leadTime Days Out',
                    style: TextStyle(
                      color: _tokens.sapphire,
                      fontWeight: FontWeight.w800,
                      fontSize: _tokens.type.bodySmall,
                    ),
                  ),
                ],
              ),
              Text(
                'Alert you when a breach is projected within this timeframe:',
                style: TextStyle(
                  color: _tokens.slate,
                  fontSize: _tokens.type.bodySmall,
                ),
              ),
              SizedBox(height: spacing.s1),
              Wrap(
                spacing: spacing.s1,
                runSpacing: spacing.s1,
                children: [
                  for (final days in _leadDays)
                    _Choice(
                      label: '$days Days',
                      selected: _leadTime == days,
                      onTap: () => setState(() => _leadTime = days),
                    ),
                ],
              ),
            ],
          ),
        ),
        SizedBox(height: spacing.s1),
        _Panel(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text(
                'Severity to notify',
                style: TextStyle(fontWeight: FontWeight.w900),
              ),
              SizedBox(height: spacing.s1),
              Wrap(
                spacing: spacing.s1,
                runSpacing: spacing.s1,
                children: [
                  _Choice(
                    label: 'Critical',
                    selected: _critical,
                    onTap: () => setState(() => _critical = !_critical),
                  ),
                  _Choice(
                    label: 'Warning',
                    selected: _warning,
                    onTap: () => setState(() => _warning = !_warning),
                  ),
                ],
              ),
            ],
          ),
        ),
        SizedBox(height: spacing.s1),
        _SwitchPanel(
          title: 'Sound chime',
          body: 'Play a sound when an alert arrives',
          value: _chime,
          onChanged: (value) => setState(() => _chime = value),
        ),
        SizedBox(height: spacing.s1),
        _SwitchPanel(
          title: 'Haptic buzz',
          body: 'Vibrate when an alert arrives',
          value: _haptic,
          onChanged: (value) => setState(() => _haptic = value),
        ),
      ],
    );
  }
}

class _Header extends StatelessWidget {
  const _Header({required this.onClose});

  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return ColoredBox(
      color: _tokens.yellowSoft,
      child: Padding(
        padding: EdgeInsets.all(spacing.s2),
        child: Row(
          children: [
            DecoratedBox(
              decoration: BoxDecoration(
                color: _tokens.ink,
                borderRadius: BorderRadius.circular(spacing.s2),
              ),
              child: SizedBox(
                width: _headerIcon,
                height: _headerIcon,
                child: Icon(
                  Icons.notifications_active_outlined,
                  color: _tokens.card,
                ),
              ),
            ),
            SizedBox(width: spacing.s1),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    'DANGER ZONE PUSH SENTINEL',
                    style: TextStyle(
                      fontWeight: FontWeight.w900,
                      fontSize: _tokens.type.bodySmall,
                    ),
                  ),
                  Text(
                    'Custom background push alerts even when app is minimized',
                    style: TextStyle(fontSize: _tokens.type.caption),
                  ),
                ],
              ),
            ),
            Semantics(
              button: true,
              label: 'Close',
              excludeSemantics: true,
              child: Material(
                color: _tokens.card,
                shape: CircleBorder(
                  side: BorderSide(color: _tokens.ink, width: _tokens.outline),
                ),
                child: InkWell(
                  key: const Key('sentinel-close'),
                  customBorder: const CircleBorder(),
                  onTap: onClose,
                  child: const SizedBox(
                    width: _headerIcon,
                    height: _headerIcon,
                    child: Icon(Icons.close),
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _TabBar extends StatelessWidget {
  const _TabBar({required this.selected, required this.onSelected});

  final _Tab selected;
  final ValueChanged<_Tab> onSelected;

  @override
  Widget build(BuildContext context) {
    return DecoratedBox(
      decoration: BoxDecoration(
        border: Border.symmetric(
          horizontal: BorderSide(color: _tokens.ink, width: _tokens.outline),
        ),
      ),
      child: Row(
        children: [
          for (final tab in _Tab.values)
            Expanded(
              child: Semantics(
                button: true,
                selected: tab == selected,
                label: tab.label,
                excludeSemantics: true,
                child: InkWell(
                  onTap: () => onSelected(tab),
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(minHeight: 48),
                    child: ColoredBox(
                      color: tab == selected ? _tokens.ink : _tokens.card,
                      child: Center(
                        child: Text(
                          tab == _Tab.history ? 'History (0)' : tab.label,
                          textAlign: TextAlign.center,
                          style: TextStyle(
                            color: tab == selected ? _tokens.card : _tokens.ink,
                            fontWeight: FontWeight.w800,
                            fontSize: _tokens.type.caption,
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

class _Footer extends StatelessWidget {
  const _Footer({required this.onCancel, required this.onSave});

  final VoidCallback onCancel;
  final VoidCallback onSave;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: _tokens.card,
        border: Border(
          top: BorderSide(color: _tokens.ink, width: _tokens.outline),
        ),
      ),
      child: Padding(
        padding: EdgeInsets.all(spacing.s2),
        child: Row(
          children: [
            OutlinedButton(
              key: const Key('sentinel-cancel'),
              onPressed: onCancel,
              style: OutlinedButton.styleFrom(
                minimumSize: const Size(96, 48),
                foregroundColor: _tokens.ink,
              ),
              child: const Text('Cancel'),
            ),
            SizedBox(width: spacing.s1),
            Expanded(
              child: FilledButton.icon(
                key: const Key('sentinel-save'),
                onPressed: onSave,
                style: FilledButton.styleFrom(
                  minimumSize: const Size(0, 48),
                  backgroundColor: _tokens.ink,
                  foregroundColor: _tokens.card,
                ),
                icon: const Icon(Icons.check, size: 18),
                label: const Text('Save Sentinel Settings'),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _Panel extends StatelessWidget {
  const _Panel({required this.child, this.fill});

  final Widget child;
  final Color? fill;

  @override
  Widget build(BuildContext context) {
    return DecoratedBox(
      decoration: BoxDecoration(
        color: fill ?? _tokens.card,
        borderRadius: BorderRadius.circular(_tokens.spacing.s2),
        border: Border.all(color: _tokens.ink, width: _tokens.outline),
      ),
      child: Padding(padding: EdgeInsets.all(_tokens.spacing.s2), child: child),
    );
  }
}

class _SwitchPanel extends StatelessWidget {
  const _SwitchPanel({
    required this.title,
    required this.body,
    required this.value,
    required this.onChanged,
    this.badge,
  });

  final String title;
  final String body;
  final bool value;
  final ValueChanged<bool> onChanged;
  final Widget? badge;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return _Panel(
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Wrap(
                  spacing: spacing.s1,
                  runSpacing: spacing.hairline,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    Text(
                      title,
                      style: const TextStyle(fontWeight: FontWeight.w900),
                    ),
                    ?badge,
                  ],
                ),
                Text(
                  body,
                  style: TextStyle(
                    color: _tokens.slate,
                    fontSize: _tokens.type.bodySmall,
                  ),
                ),
              ],
            ),
          ),
          SizedBox(width: spacing.s1),
          AppSwitch(value: value, label: title, onChanged: onChanged),
        ],
      ),
    );
  }
}

class _Choice extends StatelessWidget {
  const _Choice({
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Semantics(
      button: true,
      selected: selected,
      label: label,
      excludeSemantics: true,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(spacing.s1),
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 48, minWidth: 64),
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: selected ? _tokens.ink : _tokens.card,
              borderRadius: BorderRadius.circular(spacing.s1),
              border: Border.all(
                color: selected ? _tokens.ink : _tokens.hairlineBorder,
              ),
            ),
            child: Padding(
              padding: EdgeInsets.symmetric(horizontal: spacing.s2),
              child: Center(
                widthFactor: 1,
                child: Text(
                  label,
                  style: TextStyle(
                    color: selected ? _tokens.card : _tokens.ink,
                    fontWeight: FontWeight.w800,
                    fontSize: _tokens.type.bodySmall,
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// How an alert would look on a lock screen, with the chosen threshold and
/// lead time. It is a preview only; nothing is sent.
class _Preview extends StatelessWidget {
  const _Preview({required this.thresholdNaira, required this.leadTime});

  final int thresholdNaira;
  final int leadTime;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          'A preview of how an alert could look on a phone. Nothing is sent.',
          style: TextStyle(
            color: _tokens.slate,
            fontSize: _tokens.type.bodySmall,
          ),
        ),
        SizedBox(height: spacing.s2),
        DecoratedBox(
          decoration: BoxDecoration(
            color: const Color(0xFF0F172A),
            borderRadius: BorderRadius.circular(spacing.s3),
            border: Border.all(color: _tokens.ink, width: _tokens.outline),
          ),
          child: Padding(
            padding: EdgeInsets.all(spacing.s2),
            child: Column(
              children: [
                Text(
                  '9:41',
                  style: TextStyle(
                    color: _tokens.card,
                    fontSize: _tokens.type.balance,
                    fontWeight: FontWeight.w800,
                  ),
                ),
                SizedBox(height: spacing.s2),
                DecoratedBox(
                  decoration: BoxDecoration(
                    color: _tokens.card,
                    borderRadius: BorderRadius.circular(spacing.s2),
                  ),
                  child: Padding(
                    padding: EdgeInsets.all(spacing.s2),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          'SOLVIX  •  NOW',
                          style: TextStyle(
                            color: _tokens.slate,
                            fontSize: _tokens.type.caption,
                            fontWeight: FontWeight.w800,
                          ),
                        ),
                        SizedBox(height: spacing.hairline),
                        Text(
                          'Cash is forecast to dip below your threshold',
                          style: TextStyle(
                            color: _tokens.alertText,
                            fontWeight: FontWeight.w900,
                          ),
                        ),
                        Text(
                          'Open Solvix to see when. Threshold '
                          '${formatNaira(thresholdNaira * 100)}.',
                          style: TextStyle(fontSize: _tokens.type.bodySmall),
                        ),
                        SizedBox(height: spacing.s1),
                        Text(
                          'Window: $leadTime days ahead',
                          style: TextStyle(
                            color: _tokens.slate,
                            fontSize: _tokens.type.caption,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      ],
    );
  }
}

/// The record of alerts that were sent. None have been, because the app does
/// not send push alerts yet.
class _History extends StatelessWidget {
  const _History();

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          'Recent Danger Zone Push Logs (0)',
          style: TextStyle(
            color: _tokens.slate,
            fontWeight: FontWeight.w800,
            fontSize: _tokens.type.bodySmall,
          ),
        ),
        SizedBox(height: spacing.s1),
        const _Panel(
          child: Text(
            key: Key('sentinel-history-empty'),
            'No push alerts have been sent yet.',
          ),
        ),
      ],
    );
  }
}
