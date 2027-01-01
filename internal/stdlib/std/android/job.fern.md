# Android jobs

This module asks Android to start work of an app at a later time, for an app of `std/android`. The work runs with no activity.

## Model

The app declares a @jni class that extends `android.app.job.JobService`. `fern -apk` declares that service with the permission of a job. Each native method of the class calls the function of this module for it:

| Java method | Function |
|---|---|
| `boolean onStartJob(android.app.job.JobParameters)` | `started` |
| `boolean onStopJob(android.app.job.JobParameters)` | `stopped` |
| `void onDestroy()` | `destroyed` |

`schedule` gives Android the class, a number for the job, and the least time before it starts. Android can start the job later than that time, because it puts the work of many apps together to save the battery. A phone that does not move and has no charger can wait for some hours.

A job runs one time. An app that needs a job each day calls `schedule` again in each job.

`started` starts the loop of the app with no activity, or holds the live loop. `event` gives the event of this module in an event of the loop. `Started` carries the `Job`. The app does the work, and then it calls `finish`. Android then destroys the service, and `destroyed` lets the loop go.

`Stopped` tells that Android ended the job before the app called `finish`, such as after its longest time of some minutes. The app stops its work and calls `drop`. Android does not start the job again.

## Contracts

`started`, `stopped` and `destroyed` run on the main thread, in the native methods of the app. Call each other function on the loop thread.

Each `Started` event holds global references until `finish` or `drop`. Call one of the two, one time, for each `Started` event.

A job that must stay after a restart of the phone needs the permission `RECEIVE_BOOT_COMPLETED` in the manifest. A job that waits for a network needs the permission `ACCESS_NETWORK_STATE` in the manifest of an app for Android 14 or later.

The kinds 101 and 102 of `Posted` events belong to this module.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<events>>

<<the service>>

<<the loop>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module asks Android to start work of the app at a later time.
import "std/android";
import "std/android/job/bindings";
import "std/i64";
import "std/jni";
import "std/log";
import "std/number_parse";
```

### `events`

The text of a `Started` event has the global references to the service and to the parameters of the job, with a space between them.

```fern
<<events>>=
const STARTED: i32 = 101;

const STOPPED: i32 = 102;

// A job that runs: its service and its parameters.
pub struct Job { service: jni.Global, params: jni.Global }

// Android started a job, or it ended the job that runs.
pub enum Event { Started(Job), Stopped }

function job_of(text: string): Option[Event] {
  let (service, params) = text.split_once(" ")?;
  Some(Started(Job { service: unsafe { jni.global_from_raw(service.parse[u64]().ok()? as usize) }, params: unsafe { jni.global_from_raw(params.parse[u64]().ok()? as usize) } }))
}

// The event of this module in the event `e` of the loop, or None.
pub function event(e: android.Event): Option[Event] {
  let android.Posted(kind, arg) = e else {
    return None;
  };
  if kind == STARTED {
    return job_of(android.taken_text(arg));
  }
  if kind == STOPPED { Some(Stopped) } else { None }
}
```

### `the service`

A job can be the first call into a new process, so `started` starts the loop. When no loop takes the event, `started` deletes the references that it made.

```fern
<<the service>>=
function drop_refs(e: jni.Env, j: Job): () {
  jni.delete_global_ref(e, j.service);
  jni.delete_global_ref(e, j.params);
}

// The onStartJob of the service, with the Java boolean that it gives.
// `thread_main` is the entry of the loop of the app, as `launch.start`
// takes it. It is false when no loop took the job, and Android then ends
// the job.
pub unsafe function started(e: jni.Env, service: jni.Object, params: jni.Object, thread_main: usize): u8 {
  if android.service_ended(e, service) {
    return 0u8;
  }
  android.start_alone(e, service, thread_main, android.HOLDER_JOB);
  let j = Job { service: jni.new_global_ref(e, service), params: jni.new_global_ref(e, params) };
  if !android.tell_text(e, STARTED, (j.service.raw() as u64).to_string() + " " + (j.params.raw() as u64).to_string()) {
    drop_refs(e, j);
    return 0u8;
  }
  1u8
}

// The onStopJob of the service. It is false, so Android does not start the
// job again.
pub function stopped(e: jni.Env): u8 {
  let sent = android.tell(e, STOPPED, 0 as usize);
  0u8
}

// The onDestroy of the service: it lets the loop go, and calls the
// onDestroy of JobService.
pub function destroyed(e: jni.Env, service: jni.Object): () {
  android.end_service(e, service);
  android.hold_loop(e, android.HOLDER_JOB, false);
  let class = jni.find_class(e, "android/app/job/JobService");
  if jni.check(e).is_err() {
    return;
  }
  let done: usize = jni.call_nonvirtual_void_method_a(e, service, class.borrow(), jni.get_method_id(e, class.borrow(), "onDestroy", "()V"), jni.no_args());
  let checked = jni.check(e).is_ok();
  let dropped: usize = jni.delete_local_class(e, class);
}
```

### `the loop`

```fern
<<the loop>>=
// JobInfo.NETWORK_TYPE_ANY.
const ANY_NETWORK: i32 = 1;

// JobScheduler.RESULT_SUCCESS.
const TAKEN: i32 = 1;

// A job for `schedule`: the class of its service, its number, the least
// time in milliseconds before it starts, if it waits for a network, and if
// it stays after a restart of the phone. A job with the number of a job
// that waits takes its place.
pub struct Plan { class: string, id: i32, delay_ms: i64, network: bool, persists: bool }

function scheduler(e: jni.Env, c: bindings.Classes, context: bindings.Context): Result[bindings.JobScheduler, jni.JavaError] {
  Ok(unsafe { bindings.job_scheduler_from_raw(c.context.get_system_service(e, context, "jobscheduler")?.raw()) })
}

function asked(e: jni.Env, c: bindings.Classes, context: bindings.Context, p: Plan): Result[bool, jni.JavaError] {
  let to = scheduler(e, c, context)?;
  if to.is_null() {
    return Ok(false);
  }
  let builder = c.job_info_builder.new(e, p.id, c.component_name.new(e, context, p.class)?)?;
  c.job_info_builder.set_minimum_latency(e, builder, p.delay_ms)?;
  if p.network {
    c.job_info_builder.set_required_network_type(e, builder, ANY_NETWORK)?;
  }
  c.job_info_builder.set_persisted(e, builder, p.persists)?;
  Ok(c.job_scheduler.schedule(e, to, c.job_info_builder.build(e, builder)?)? == TAKEN)
}

// Asks Android to start the job `p`. It is false when Android did not take
// it, such as for a permission that the manifest does not have.
pub function schedule(ctx: android.App, p: Plan): bool {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 32) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  match asked(e, c, unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) }, p) {
    Ok(done) => {
      return done;
    },
    Err(why) => {
      log.warn("job: not scheduled: " + why.message());
      return false;
    }
  }
}

function unasked(e: jni.Env, c: bindings.Classes, context: bindings.Context, id: i32): Result[(), jni.JavaError] {
  let to = scheduler(e, c, context)?;
  if to.is_null() {
    return Ok(());
  }
  c.job_scheduler.cancel(e, to, id)
}

// Takes back the job with the number `id`. Android sends `Stopped` when it
// runs.
pub function cancel(ctx: android.App, id: i32): () {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 32) {
    return;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(c) = bindings.classes(e) else {
    return;
  };
  defer c.release(e);
  if let Err(why) = unasked(e, c, unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) }, id) {
    log.warn("job: not cancelled: " + why.message());
  }
}

// The number of the job `j`, or 0 after an error of Java.
pub function id(ctx: android.App, j: Job): i32 {
  let e = android.env(ctx);
  let Ok(c) = bindings.job_parameters_class(e) else {
    return 0;
  };
  defer c.release(e);
  c.get_job_id(e, unsafe { bindings.job_parameters_from_raw(j.params.raw()) }).unwrap_or(0)
}

// Deletes the references of the job `j` that Android ended. Do not use `j`
// after this call.
pub function drop(ctx: android.App, j: Job): () {
  drop_refs(android.env(ctx), j);
}

// Tells Android that the work of the job `j` is complete. Do not use `j`
// after this call.
pub function finish(ctx: android.App, j: Job): () {
  let e = android.env(ctx);
  if let Ok(c) = bindings.job_service_class(e) {
    if let Err(why) = c.job_finished(e, unsafe { bindings.job_service_from_raw(j.service.raw()) }, unsafe { bindings.job_parameters_from_raw(j.params.raw()) }, false) {
      log.warn("job: not finished: " + why.message());
    }
    c.release(e);
  }
  drop_refs(e, j);
}
```
