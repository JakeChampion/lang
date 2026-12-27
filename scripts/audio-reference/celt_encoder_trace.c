/* Encoder analysis and frame traces from unmodified, pinned libopus.
 * Include the translation unit to call its private MDCT analysis function.
 * The linked archive supplies the other unmodified reference components. */
#include "config.h"
#define OPUS_BUILD 1
#define VAR_ARRAYS 1
#include "celt/celt_encoder.c"
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static uint32_t random_state;
static unsigned random_value(void) {
  random_state = random_state * UINT32_C(1664525) + UINT32_C(1013904223);
  return random_state >> 8;
}
static float random_float(float low, float high) {
  return low + (high-low) * (float)(random_value()%65536) / 65536.f;
}
static uint32_t bits(float value) {
  uint32_t result;
  memcpy(&result, &value, 4);
  return result;
}
static uint32_t hash(const float *values, int count) {
  uint32_t result = 0;
  for (int i=0; i<count; ++i) result = result*31U + bits(values[i]);
  return result;
}
static uint32_t crc(const unsigned char *bytes, int count) {
  uint32_t c = UINT32_MAX;
  for (int i=0; i<count; ++i) {
    c ^= bytes[i];
    for (int b=0; b<8; ++b) c = (c>>1)^((c&1U)?UINT32_C(0xedb88320):0U);
  }
  return ~c;
}
static void spectrum(const CELTMode *mode) {
  const int rates[] = {1,2,3,4,6};
  int cc = 1+random_value()%2, c=1;
  if (cc==2) c=1+random_value()%2;
  int lm=random_value()%4, short_blocks=0;
  if (lm>0 && random_value()%2) short_blocks=1<<lm;
  int upsample=rates[random_value()%5];
  int end=13+random_value()%9, eff_end=end;
  if (random_value()%3==0) eff_end=1+random_value()%end;
  float amplitude=random_float(1.f,30000.f);
  int n=120<<lm;
  float input[2160], freq[1920]={0}, energy[42]={0}, x[1920]={0}, logs[42]={0};
  for (int i=0;i<cc*(n+120);++i) input[i]=random_float(-amplitude,amplitude);
  compute_mdcts(mode,short_blocks,input,freq,c,cc,lm,upsample,0);
  compute_band_energies(mode,freq,energy,eff_end,c,lm,0);
  normalise_bands(mode,freq,x,energy,eff_end,c,1<<lm);
  amp2Log2(mode,eff_end,end,energy,logs,c);
  printf("m %d %d %d %d %d %d %d",cc,c,lm,short_blocks,upsample,end,eff_end);
  for(int ch=0;ch<c;++ch) printf(" %u %u %u %u",hash(freq+ch*n,n),hash(energy+ch*21,eff_end),
    hash(x+ch*n,(1<<lm)*mode->eBands[eff_end]),hash(logs+ch*21,end));
  puts("");
}
static void spread(const CELTMode *mode) {
  int c=1+random_value()%2, lm=random_value()%4, end=1+random_value()%21;
  float x[1920];
  for(int i=0;i<c*(120<<lm);++i) {
    float value=random_float(-1.f,1.f);
    if(random_value()%3==0) value*=0.05f;
    x[i]=value;
  }
  int weights[21];
  for(int i=0;i<21;++i) weights[i]=1+random_value()%32;
  int average=random_value()%512, hf=random_value()%40, tapset=random_value()%3;
  int last=random_value()%4, update=random_value()%2;
  int decision=spreading_decision(mode,x,&average,last,&hf,&tapset,update,end,c,1<<lm,weights);
  printf("s %d %d %d %d %d | %d %d %d %d\n",c,lm,end,last,update,decision,average,hf,tapset);
}
static void hysteresis(void) {
  int n=1+random_value()%8;
  float t=random_float(0.f,10.f), thresholds[8], margins[8];
  for(int i=0;i<n;++i) {
    float step=random_float(0.1f,5.f), h=random_float(0.f,1.f);
    t+=step;
    thresholds[i]=t;
    margins[i]=h;
  }
  float value=random_float(0.f,t+5.f);
  int previous=random_value()%(n+1);
  int result=hysteresis_decision(value,thresholds,margins,n,previous);
  printf("h %d %u %d %d\n",n,bits(value),previous,result);
}
static int random_bit(void) { return random_value()%2; }
static void transient(void) {
  int lm=random_value()%4, n=(120<<lm)+120, c=1+random_value()%2, weak=random_bit();
  float amplitude=random_float(0.5f,30000.f), x[2160];
  for(int i=0;i<c*n;++i) x[i]=random_float(-amplitude,amplitude);
  if(random_bit()) {
    int at=random_value()%(c*n), width=random_value()%40;
    float gain=random_float(2.f,80.f);
    for(int i=at;i<at+1+width && i<c*n;++i) x[i]*=gain;
  }
  float estimate=0.f;
  int channel=0, weak_transient=0;
  int result=transient_analysis(x,n,c,&estimate,&channel,weak,&weak_transient);
  printf("t %d %d %d %d %d %u %d\n",lm,c,weak,result,weak_transient,bits(estimate),channel);
}
static void preemphasis(const CELTMode *mode) {
  static float input[2*2880], output[2880];
  int cc=1+random_value()%2, up=1+random_value()%3, n=120*up*(1+random_value()%8), clip=random_bit(), c=random_value()%cc;
  float memory=random_float(-30000.f,30000.f);
  for(int i=0;i<cc*n;++i) input[i]=random_float(-2.5f,2.5f);
  celt_preemphasis(input+c,output,n,cc,up,mode->preemph,&memory,clip);
  printf("p %d %d %d %d %d %u %u\n",cc,up,n,clip,c,hash(output,n),bits(memory));
}
static void patch(void) {
  int c=1+random_value()%2, start=random_value()%5, end=13+random_value()%9;
  float before[42], after[42];
  for(int i=0;i<42;++i) { before[i]=random_float(-12.f,18.f); after[i]=random_float(-12.f,18.f); }
  printf("x %d %d %d %d\n",c,start,end,patch_transient_decision(after,before,21,start,end,c));
}
static void dynalloc(const CELTMode *mode, AnalysisInfo *analysis) {
  float e[42], e2[42], old[42], surround[42]={0};
  for(int i=0;i<42;++i) { e[i]=random_float(-10.f,20.f); e2[i]=random_float(-10.f,20.f); old[41-i]=e[i]; }
  if(!random_bit()) for(int i=0;i<21;++i) surround[i]=random_float(0.f,2.f);
  int start=random_value()%3, end=13+random_value()%9, c=1+random_value()%2, depth=8+random_value()%17;
  int transient=random_bit(), vbr=random_bit(), constrained=random_bit(), lm=random_value()%4, bytes=10+random_value()%190;
  int lfe=random_value()%8==0, offsets[21]={0}, importance[21]={0}, weights[21]={0}, boost=0;
  float max_depth=dynalloc_analysis(e,e2,old,21,start,end,c,offsets,depth,mode->logN,transient,vbr,constrained,mode->eBands,
    lm,bytes,&boost,lfe,surround,analysis,importance,weights);
  printf("d %d %d %d %d %d %d %d %d %d %d %u %d |",start,end,c,depth,transient,vbr,constrained,lm,bytes,lfe,bits(max_depth),boost);
  for(int i=0;i<21;++i) printf(" %d",offsets[i]);
  printf(" |");
  for(int i=start;i<end;++i) printf(" %d",importance[i]);
  printf(" |");
  for(int i=0;i<end;++i) printf(" %d",weights[i]);
  puts("");
}
static void target(const CELTMode *mode, AnalysisInfo *analysis) {
  int base=100+random_value()%3900, lm=random_value()%4, bitrate=6000+random_value()%194000, last=0;
  if(!random_bit()) last=13+random_value()%9;
  int c=1+random_value()%2, intensity=random_value()%22, constrained=random_bit();
  float saving=random_float(-1.f,2.f);
  int boost=random_value()%800;
  float estimate=random_float(0.f,1.f);
  int change=random_bit();
  float depth=random_float(-10.f,30.f);
  int lfe=random_value()%8==0, mask=random_value()%4==0;
  float masking=random_float(-2.f,2.f), temporal=random_float(-3.f,3.f);
  int result=compute_vbr(mode,analysis,base,lm,bitrate,last,c,intensity,constrained,saving,boost,estimate,change,depth,lfe,mask,masking,temporal);
  printf("v %d %d %d %d %d %d %d %d %d\n",base,lm,bitrate,last,c,intensity,constrained,mask,result);
}
static void rates(const CELTMode *mode) {
  AnalysisInfo analysis={0};
  unsigned which=random_value()%2;
  analysis.valid=random_bit();
  analysis.activity=random_float(0.f,1.f);
  analysis.tonality=random_float(0.f,1.f);
  for(int i=0;i<LEAK_BANDS;++i) analysis.leak_boost[i]=random_value()%256;
  if(which==0) dynalloc(mode,&analysis); else target(mode,&analysis);
}
static void frames(int cases, int upsample, int end) {
  for(int k=0;k<cases;++k) {
    int cc=1+random_value()%2, rate_mode=random_value()%3;
    int bitrate=6000+random_value()%250000, complexity=random_value()%11, loss=0;
    if(random_value()%4==0) loss=random_value()%20;
    int error;
    CELTEncoder *st=calloc(1,(size_t)celt_encoder_get_size(cc));
    if(!st) exit(3);
    error=celt_encoder_init(st,48000,cc,0);
    if(error) exit(3);
    st->signalling=0;
    st->upsample=upsample; st->end=end; st->bitrate=bitrate;
    st->vbr=rate_mode!=0; st->constrained_vbr=rate_mode==2; st->complexity=complexity; st->loss_rate=loss;
    int lm=random_value()%4, period=8+random_value()%1000;
    float pattern[2016];
    for(int i=0;i<cc*period;++i) pattern[i]=random_float(-1.f,1.f);
    float noise=random_float(0.f,0.5f);
    int count=1+random_value()%6, max_bytes=2+random_value()%1274;
    printf("c %d %d %d %d %d %d %d %d\n",cc,rate_mode,bitrate,complexity,loss,lm,count,max_bytes);
    int t=0, n=(120<<lm)/upsample;
    for(int f=0;f<count;++f) {
      float gain=0.f, pcm[1920];
      if(random_value()%5!=0) gain=random_float(0.f,1.f);
      for(int i=0;i<n;++i) {
        for(int c=0;c<cc;++c) {
          float value=random_float(-1.f,1.f);
          pcm[i*cc+c]=gain*(0.7f*pattern[c*period+t%period]+noise*value);
        }
        ++t;
      }
      unsigned char packet[1276];
      ec_enc coder;
      ec_enc_init(&coder,packet,IMIN(max_bytes,1275));
      int length=celt_encode_with_ec(st,pcm,n,packet,max_bytes,&coder);
      uint32_t checksum=length<0?0:crc(packet,length);
      printf("f %d %u %u\n",length,checksum,st->rng);
    }
    free(st);
  }
}
int main(int argc, char **argv) {
  if(argc!=6) return 2;
  random_state=(uint32_t)strtoul(argv[2],NULL,10);
  int cases=atoi(argv[3]), error;
  const CELTMode *mode=opus_custom_mode_create(48000,960,&error);
  if(error || !mode) return 3;
  if(!strcmp(argv[1],"encode")) frames(cases,atoi(argv[4]),atoi(argv[5]));
  else if(!strcmp(argv[1],"analysis")) {
    for(int i=0;i<cases;++i) {
      unsigned which=random_value()%3;
      if(which==0) spectrum(mode); else if(which==1) spread(mode); else hysteresis();
    }
  } else if(!strcmp(argv[1],"signal")) {
    for(int i=0;i<cases;++i) {
      unsigned which=random_value()%3;
      if(which==0) transient(); else if(which==1) preemphasis(mode); else patch();
    }
  } else if(!strcmp(argv[1],"rates")) {
    for(int i=0;i<cases;++i) rates(mode);
  } else return 2;
  return 0;
}
