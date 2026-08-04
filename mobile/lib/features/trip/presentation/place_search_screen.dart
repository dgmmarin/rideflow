import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:latlong2/latlong.dart';

import '../../../core/api/maps_api.dart';

/// Full-screen place search. Returns the chosen [PlaceSuggestion] via
/// Navigator.pop, or null if dismissed.
class PlaceSearchScreen extends ConsumerStatefulWidget {
  const PlaceSearchScreen({super.key, this.near});

  /// Bias results toward this point (usually the rider's location).
  final LatLng? near;

  @override
  ConsumerState<PlaceSearchScreen> createState() => _PlaceSearchScreenState();
}

class _PlaceSearchScreenState extends ConsumerState<PlaceSearchScreen> {
  final _controller = TextEditingController();
  Timer? _debounce;
  List<PlaceSuggestion> _results = const [];
  bool _loading = false;
  String? _error;

  @override
  void dispose() {
    _debounce?.cancel();
    _controller.dispose();
    super.dispose();
  }

  void _onChanged(String value) {
    _debounce?.cancel();
    if (value.trim().isEmpty) {
      setState(() => _results = const []);
      return;
    }
    _debounce = Timer(const Duration(milliseconds: 250), () => _search(value));
  }

  Future<void> _search(String query) async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final results = await ref
          .read(mapsApiProvider)
          .autocomplete(query, near: widget.near);
      if (mounted) setState(() => _results = results);
    } catch (e) {
      if (mounted) setState(() => _error = e.toString());
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: TextField(
          key: const Key('place_search_field'),
          controller: _controller,
          autofocus: true,
          decoration: const InputDecoration(
            hintText: 'Search destination',
            border: InputBorder.none,
          ),
          onChanged: _onChanged,
        ),
      ),
      body: _error != null
          ? Center(child: Text(_error!))
          : ListView(
              children: [
                if (_loading) const LinearProgressIndicator(),
                for (final s in _results)
                  ListTile(
                    key: Key('place_${s.placeId}'),
                    leading: const Icon(Icons.location_on_outlined),
                    title: Text(s.primaryText),
                    subtitle: Text(s.secondaryText),
                    onTap: () => Navigator.of(context).pop(s),
                  ),
              ],
            ),
    );
  }
}
