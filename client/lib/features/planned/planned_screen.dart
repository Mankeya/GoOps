import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../design_system/components.dart';
import '../shell/app_shell.dart';

/// Sections of the reference whose backend arrives in a later version. They
/// stay in the navigation (stable IA) and say honestly when they arrive.
enum PlannedSection {
  /// Agents (v0.5).
  agents(
    '/agents',
    'Agents',
    'Lightweight collectors installed inside each network.',
    Ico.cpu,
    'Agents arrive in v0.5',
    'The Go agent will report CPU, memory, disks and services from inside each network. Until then, devices are watched by agentless ICMP, TCP and HTTP checks.',
  ),

  /// Incidents (v0.7).
  incidents(
    '/incidents',
    'Incidents',
    'Opened automatically when a check changes state.',
    Ico.circleAlert,
    'Incidents arrive in v0.7',
    'Each state change is already recorded. Open a device to see its recent changes, or Monitoring for the probe.',
  ),

  /// Topology (v0.7).
  topology(
    '/topology',
    'Topology',
    'How your devices connect to each other.',
    Ico.workflow,
    'Topology arrives in v0.7',
    'The map of links between switches, firewalls and servers will be drawn here once neighbours are collected.',
  ),

  /// Reports (v1.0).
  reports(
    '/reports',
    'Reports',
    'Availability and SLA over time.',
    Ico.chartNoAxesColumn,
    'Reports arrive in v1.0',
    'Hourly rollups and state transitions are already stored for SLA. Per-device latency history is on each device.',
  ),

  /// Settings.
  settings(
    '/settings',
    'Settings',
    'Members, roles and notifications.',
    Ico.settings,
    'Settings are not editable yet',
    'Users and roles are managed through the API for now. Notification channels arrive with alerts in v0.7.',
  ),

  /// Unknown path.
  notFound(
    '/404',
    'Page not found',
    'This address does not match any page.',
    Ico.circleHelp,
    'Nothing here',
    'The link may be old or mistyped. Go back to the overview.',
  );

  const PlannedSection(this.path, this.title, this.subtitle, this.icon, this.head, this.body);

  /// Route path.
  final String path;

  /// Page title.
  final String title;

  /// Line under the title.
  final String subtitle;

  /// Icon.
  final IconData icon;

  /// Empty state title.
  final String head;

  /// Empty state body.
  final String body;
}

/// Honest empty state for a planned section.
class PlannedScreen extends StatelessWidget {
  /// Creates the screen.
  const PlannedScreen(this.section, {super.key});

  /// The section.
  final PlannedSection section;

  @override
  Widget build(BuildContext context) {
    final page = PageBody(
      children: [
        PageHeader(title: section.title, subtitle: Text(section.subtitle)),
        Box(
          child: EmptyState(
            icon: section.icon,
            title: section.head,
            body: section.body,
            actions: [
              if (section == PlannedSection.incidents) GoButton(label: 'Open devices', onPressed: () => context.go('/devices')),
              if (section == PlannedSection.notFound) GoButton(label: 'Go to overview', onPressed: () => context.go('/')),
            ],
          ),
        ),
      ],
    );
    return section == PlannedSection.notFound ? Scaffold(body: page) : page;
  }
}
