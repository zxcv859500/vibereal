#pragma once
#include "behavior_forms.hpp"
#include <memory>

namespace behaviorui {
bool editCatalogItem(forms::Environment &, HWND, const Json &definitions, const Json &variables,
                     Json &item, const wchar_t *title, const Json &signals=Json::array(),
                     const Json &event=Json{{"type","start"}}, const values::Context *context=nullptr);
bool editAction(forms::Environment &,HWND,const values::Context &,Json &);
// A single tree represents every if branch, avoiding recursively nested dialogs.
class ActionTree {
    struct Impl;std::unique_ptr<Impl> impl;
public:
    ActionTree(forms::Modal &,Json &,values::Context,int id,int x,int y,int width,int height);
    ~ActionTree();
    void refresh();
    void context(values::Context);
    void command(int operation); // add, edit, remove, up, down
    HWND handle()const;
};
}
