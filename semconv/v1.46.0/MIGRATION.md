<!-- Generated. DO NOT MODIFY. -->
# Migration from v1.45.0 to v1.46.0

The `go.opentelemetry.io/otel/semconv/v1.46.0` package should be a drop-in replacement for `go.opentelemetry.io/otel/semconv/v1.45.0` with the following exceptions.

## Metric API changes

The following changes affect metric subpackages, which are not included in the root-package symbol comparison below.

### Database operation duration buckets

`dbconv.NewClientOperationDuration` now advises the [v1.46.0 database operation duration boundaries](https://github.com/open-telemetry/semantic-conventions/blob/v1.46.0/docs/db/database-metrics.md#metric-dbclientoperationduration):
`[0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10]`.
In v1.45.0, `dbconv.NewClientOperationDuration` did not advise explicit bucket boundaries, so callers without custom options or an SDK view received the SDK default boundaries; the v1.46.0 specification also adds intermediate `0.0025`, `0.025`, `0.25`, and `2.5` second boundaries to the previous `0.001` to `10` second spec recommendation.
Callers can still override the bucket advice with `metric.WithExplicitBucketBoundaries`, and SDK views take precedence.
Review histogram queries and dashboards that depend on specific bucket boundaries.

### Kubernetes pod volume metrics

In `k8sconv`, replace `VolumeTypeAttr` and its `VolumeType...` values with `PodVolumeTypeAttr` and `PodVolumeType...`.
`VolumeTypeLocal` is removed because `local` is deprecated on `k8s.pod.volume.type`; use `PodVolumeTypePersistentVolumeClaim` with `AttrPodVolumeType` and report the backing PersistentVolume type via `AttrPersistentvolumeType(PersistentvolumeTypeLocal)` (`k8s.persistentvolume.type`) instead.

The following changes apply to `PodVolumeAvailable`, `PodVolumeCapacity`, `PodVolumeUsage`, `PodVolumeInodeCount`, `PodVolumeInodeUsed`, `PodVolumeInodeFree`, and their `Observable` variants:

- The required volume-name argument on synchronous `Add` methods now emits `k8s.pod.volume.name` instead of `k8s.volume.name`.
- Rename `AttrVolumeName` (on observable variants) to `AttrPodVolumeName` and `AttrVolumeType` to `AttrPodVolumeType`.
- Optional `AttrPersistentvolumeclaimName`, `AttrPersistentvolumeName`, and `AttrPersistentvolumeType` (`PersistentvolumeTypeAttr`) helpers are added for PersistentVolume-backed pod volumes.
- Update `AddSet` callers and telemetry queries, dashboards, and alerts that filter or group by `k8s.volume.name` or `k8s.volume.type`.

### Sampled and cumulative metrics

`goconv` adds `MutexWaitTime` (`Float64Counter`) and `MutexWaitTimeObservable` (`Float64ObservableCounter`) for `go.mutex.wait.time` (unit `s`).
`k8sconv` adds `PodFilesystemInodeUsed` (`Int64UpDownCounter`) and `PodFilesystemInodeUsedObservable` (`Int64ObservableUpDownCounter`) for `k8s.pod.filesystem.inode.used` (unit `{inode}`).
`systemconv` adds Linux Pressure Stall Information (PSI) counters (`CPULinuxPressureSomeTime`, `IOLinuxPressureSomeTime`, `IOLinuxPressureFullTime`, `IrqLinuxPressureFullTime`, `MemoryLinuxPressureSomeTime`, `MemoryLinuxPressureFullTime`, and their `Observable` variants; `Float64Counter` / `Float64ObservableCounter`, unit `s`) and Linux `/proc/meminfo` up/down counters (`MemoryLinuxFree`, `MemoryLinuxBuffers`, `MemoryLinuxCached`, and their `Observable` variants; `Int64UpDownCounter` / `Int64ObservableUpDownCounter`, unit `By`), which replace the `free`, `buffers`, and `cached` states removed from `system.memory.state` in v1.45.0.

Synchronous counters and up/down counters take deltas.
When reading cumulative counters (such as `/sync/mutex/wait/total:seconds` or `/proc/pressure/*` totals) or sampled absolute values (such as `/proc/meminfo` or Kubelet stats), prefer the `Observable` variants with `metric.WithFloat64Callback` or `metric.WithInt64Callback`.

## Attribute and telemetry renames

### FaaS attributes

- Replace `semconv.FaaSColdstart` and `FaaSColdstartKey` with `FaaSInvocationColdStart` and `FaaSInvocationColdStartKey`. The emitted key changes from `faas.coldstart` to `faas.invocation.cold_start`.
- Replace `semconv.FaaSInstance` and `FaaSInstanceKey` with `FaaSInstanceID` and `FaaSInstanceIDKey`. The emitted key changes from `faas.instance` to `faas.instance.id`.

Update attribute filters, queries, and dashboards for both renamed keys.

### Kubernetes volume and HPA attributes

- Replace `semconv.K8SVolumeName` and `K8SVolumeNameKey` with `K8SPodVolumeName` and `K8SPodVolumeNameKey` (`k8s.volume.name` to `k8s.pod.volume.name`).
- Replace `semconv.K8SVolumeTypeKey` and `K8SVolumeType...` with `K8SPodVolumeTypeKey` and `K8SPodVolumeType...` (`k8s.volume.type` to `k8s.pod.volume.type`). Replace `K8SVolumeTypeLocal` with `K8SPersistentvolumeTypeLocal` (`k8s.persistentvolume.type`).
- The `K8SHPAScaletargetref...` to `K8SHPAScaleTargetRef...` renames below also change the emitted keys from `k8s.hpa.scaletargetref.{api_version,kind,name}` to `k8s.hpa.scale_target_ref.{api_version,kind,name}`.

Update attribute filters, queries, and dashboards that reference the old keys.

### Client-side conventions removed from core

The `app.*`, `browser.*`, `device.*`, and `session.*` attributes were deprecated in the core OpenTelemetry Semantic Conventions registry in favor of [semantic-conventions-client-side](https://github.com/open-telemetry/semantic-conventions-client-side) and are therefore excluded from `go.opentelemetry.io/otel/semconv/v1.46.0`.
Callers that still emit these attributes can continue importing `go.opentelemetry.io/otel/semconv/v1.45.0` for those keys or construct `attribute.Key` values directly.

## Renames

The following renames have been introduced to better match Go and industry naming standards.
Be sure to update any use from `go.opentelemetry.io/otel/semconv/v1.45.0` with the equivalent in `go.opentelemetry.io/otel/semconv/v1.46.0`.

| `v1.45.0` | `v1.46.0` |
| --- | --- |
| `K8SHPAScaletargetrefAPIVersion` | `K8SHPAScaleTargetRefAPIVersion` |
| `K8SHPAScaletargetrefAPIVersionKey` | `K8SHPAScaleTargetRefAPIVersionKey` |
| `K8SHPAScaletargetrefKind` | `K8SHPAScaleTargetRefKind` |
| `K8SHPAScaletargetrefKindKey` | `K8SHPAScaleTargetRefKindKey` |
| `K8SHPAScaletargetrefName` | `K8SHPAScaleTargetRefName` |
| `K8SHPAScaletargetrefNameKey` | `K8SHPAScaleTargetRefNameKey` |

## Removed

The following declarations have been removed.
Refer to the [OpenTelemetry Semantic Conventions documentation] for deprecation instructions.

If the type is not listed in the documentation as deprecated, it has been removed in this version due to lack of applicability or use.
If you use any of these non-deprecated declarations in your Go application, please [open an issue] describing your use-case.

- `AppBuildID`
- `AppBuildIDKey`
- `AppCrashID`
- `AppCrashIDKey`
- `AppInstallationID`
- `AppInstallationIDKey`
- `AppJankFrameCount`
- `AppJankFrameCountKey`
- `AppJankPeriod`
- `AppJankPeriodKey`
- `AppJankThreshold`
- `AppJankThresholdKey`
- `AppScreenCoordinateX`
- `AppScreenCoordinateXKey`
- `AppScreenCoordinateY`
- `AppScreenCoordinateYKey`
- `AppScreenID`
- `AppScreenIDKey`
- `AppScreenName`
- `AppScreenNameKey`
- `AppWidgetID`
- `AppWidgetIDKey`
- `AppWidgetName`
- `AppWidgetNameKey`
- `BrowserBrands`
- `BrowserBrandsKey`
- `BrowserDocumentURLFull`
- `BrowserDocumentURLFullKey`
- `BrowserLanguage`
- `BrowserLanguageKey`
- `BrowserMobile`
- `BrowserMobileKey`
- `BrowserPlatform`
- `BrowserPlatformKey`
- `BrowserWebVitalDelta`
- `BrowserWebVitalDeltaKey`
- `BrowserWebVitalID`
- `BrowserWebVitalIDKey`
- `BrowserWebVitalNameCls`
- `BrowserWebVitalNameFcp`
- `BrowserWebVitalNameInp`
- `BrowserWebVitalNameKey`
- `BrowserWebVitalNameLcp`
- `BrowserWebVitalNameTtfb`
- `BrowserWebVitalNavigationTypeBackForward`
- `BrowserWebVitalNavigationTypeBackForwardCache`
- `BrowserWebVitalNavigationTypeKey`
- `BrowserWebVitalNavigationTypeNavigate`
- `BrowserWebVitalNavigationTypePrerender`
- `BrowserWebVitalNavigationTypeReload`
- `BrowserWebVitalNavigationTypeRestore`
- `BrowserWebVitalRatingGood`
- `BrowserWebVitalRatingKey`
- `BrowserWebVitalRatingNeedsImprovement`
- `BrowserWebVitalRatingPoor`
- `BrowserWebVitalValue`
- `BrowserWebVitalValueKey`
- `DeviceID`
- `DeviceIDKey`
- `DeviceManufacturer`
- `DeviceManufacturerKey`
- `DeviceModelIdentifier`
- `DeviceModelIdentifierKey`
- `DeviceModelName`
- `DeviceModelNameKey`
- `FaaSColdstart`
- `FaaSColdstartKey`
- `FaaSInstance`
- `FaaSInstanceKey`
- `K8SVolumeName`
- `K8SVolumeNameKey`
- `K8SVolumeTypeConfigMap`
- `K8SVolumeTypeDownwardAPI`
- `K8SVolumeTypeEmptyDir`
- `K8SVolumeTypeKey`
- `K8SVolumeTypeLocal`
- `K8SVolumeTypePersistentVolumeClaim`
- `K8SVolumeTypeSecret`
- `SessionID`
- `SessionIDKey`
- `SessionPreviousID`
- `SessionPreviousIDKey`

[OpenTelemetry Semantic Conventions documentation]: https://github.com/open-telemetry/semantic-conventions
[open an issue]: https://github.com/open-telemetry/opentelemetry-go/issues/new?template=Blank+issue
